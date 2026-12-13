#!/usr/bin/env node
// Measures the model spend of this project from the Claude Code session logs.
// For each session (subagent logs included) it prints the active time, the tokens and the cost,
// and then a total line.
//
// Usage (from the repo root):
//   node scripts/measure-costs.js                         all sessions of this project
//   node scripts/measure-costs.js --since-commit <ref>    only after the commit time of <ref>
//   node scripts/measure-costs.js --until-commit <ref>    only up to the commit time of <ref>
//   node scripts/measure-costs.js --since <ISO> --until <ISO>
//   node scripts/measure-costs.js --dir <log dir>         read the logs from another folder
//
// The cost is an estimate from the token counts at list prices, not an invoice.

const fs = require('fs');
const os = require('os');
const path = require('path');
const { execFileSync } = require('child_process');

// List prices in USD per million tokens.
// Cache writes use the 1-hour cache price, which is 2 times the input price.
const PRICES_PER_MILLION_TOKENS = {
  opus: { input: 4, output: 20, cacheWrite: 8, cacheRead: 0.2 },
  sonnet: { input: 2, output: 10, cacheWrite: 4, cacheRead: 0.1 },
  haiku: { input: 0.1, output: 0.5, cacheWrite: 0.2, cacheRead: 0.01 },
};

// A pause longer than this between two log entries does not count as active time.
const MAX_ACTIVE_GAP_MINUTES = 15;

// The memory folder holds notes, not session logs.
const SKIPPED_FOLDERS = ['memory'];

function main() {
  const options = readOptions(process.argv.slice(2));
  const alreadyCounted = new Set();
  const unpricedModels = new Set();
  const total = emptySummary();

  printHeader(options);

  for (const logFile of findLogFiles(options.logDir)) {
    const summary = summarizeLogFile(logFile, options, alreadyCounted, unpricedModels);
    if (summary.cost === 0) {
      continue;
    }
    addTo(total, summary);
    printSessionRow(path.basename(logFile), summary);
  }

  printTotalRow(total);
  if (unpricedModels.size > 0) {
    console.log(`not priced (unknown model): ${[...unpricedModels].join(', ')}`);
  }
}

// ---------------------------------------------------------------------------
// Options

function readOptions(args) {
  const valueOf = (name) => {
    const index = args.indexOf(name);
    return index >= 0 ? args[index + 1] : null;
  };

  return {
    logDir: valueOf('--dir') || defaultLogDir(),
    since: timeFromOptions(valueOf('--since-commit'), valueOf('--since')),
    until: timeFromOptions(valueOf('--until-commit'), valueOf('--until')),
  };
}

function timeFromOptions(commitRef, isoTime) {
  if (commitRef) {
    return commitTime(commitRef);
  }
  if (isoTime) {
    return new Date(isoTime);
  }
  return null;
}

function commitTime(commitRef) {
  const output = execFileSync('git', ['log', '-1', '--format=%cI', commitRef], { encoding: 'utf8' });
  return new Date(output.trim());
}

// Claude Code keeps the logs of a project in ~/.claude/projects/<folder name>.
// The folder name is the project path with each non-alphanumeric character replaced by '-'.
function defaultLogDir() {
  const folderName = process.cwd().replace(/[^A-Za-z0-9]/g, '-');
  return path.join(os.homedir(), '.claude', 'projects', folderName);
}

// ---------------------------------------------------------------------------
// Reading the logs

function findLogFiles(folder) {
  const files = [];
  for (const entry of fs.readdirSync(folder, { withFileTypes: true })) {
    const fullPath = path.join(folder, entry.name);
    if (entry.isDirectory() && !SKIPPED_FOLDERS.includes(entry.name)) {
      files.push(...findLogFiles(fullPath));
    } else if (entry.isFile() && entry.name.endsWith('.jsonl')) {
      files.push(fullPath);
    }
  }
  return files;
}

function readLogEntries(logFile) {
  const entries = [];
  for (const line of fs.readFileSync(logFile, 'utf8').split('\n')) {
    if (line.trim() === '') {
      continue;
    }
    try {
      entries.push(JSON.parse(line));
    } catch {
      // A line that is not valid JSON (for example, a partly written last line) is skipped.
    }
  }
  return entries;
}

function isInTimeRange(time, options) {
  if (options.since && time < options.since) {
    return false;
  }
  if (options.until && time > options.until) {
    return false;
  }
  return true;
}

// ---------------------------------------------------------------------------
// Summing one session

function emptySummary() {
  return {
    activeMinutes: 0,
    inputTokens: 0,
    outputTokens: 0,
    cacheWriteTokens: 0,
    cacheReadTokens: 0,
    cost: 0,
    models: new Set(),
    firstTime: null,
    lastTime: null,
  };
}

function summarizeLogFile(logFile, options, alreadyCounted, unpricedModels) {
  const summary = emptySummary();

  for (const entry of readLogEntries(logFile)) {
    if (!entry.timestamp) {
      continue;
    }
    const time = new Date(entry.timestamp);
    if (!isInTimeRange(time, options)) {
      continue;
    }
    addActiveTime(summary, time);

    const usage = modelUsageOf(entry);
    if (!usage) {
      continue;
    }
    // One API response can be written to several log lines. Count it only one time.
    const responseKey = `${entry.message.id}:${entry.requestId}`;
    if (alreadyCounted.has(responseKey)) {
      continue;
    }
    alreadyCounted.add(responseKey);

    const model = entry.message.model;
    const prices = pricesFor(model);
    if (!prices) {
      unpricedModels.add(model);
      continue;
    }
    summary.models.add(model);
    addUsage(summary, usage, prices);
  }

  return summary;
}

function addActiveTime(summary, time) {
  if (summary.lastTime) {
    const gapMinutes = (time - summary.lastTime) / 60000;
    if (gapMinutes <= MAX_ACTIVE_GAP_MINUTES) {
      summary.activeMinutes += gapMinutes;
    }
  }
  summary.firstTime = summary.firstTime || time;
  summary.lastTime = time;
}

// Only the model answers ("assistant" entries) carry token usage.
function modelUsageOf(entry) {
  if (entry.type !== 'assistant' || !entry.message || !entry.message.usage) {
    return null;
  }
  return entry.message.usage;
}

function pricesFor(model) {
  const family = Object.keys(PRICES_PER_MILLION_TOKENS).find((name) => model && model.includes(name));
  return family ? PRICES_PER_MILLION_TOKENS[family] : null;
}

function addUsage(summary, usage, prices) {
  const input = usage.input_tokens || 0;
  const output = usage.output_tokens || 0;
  const cacheWrite = usage.cache_creation_input_tokens || 0;
  const cacheRead = usage.cache_read_input_tokens || 0;

  summary.inputTokens += input;
  summary.outputTokens += output;
  summary.cacheWriteTokens += cacheWrite;
  summary.cacheReadTokens += cacheRead;

  const costInMillionTokens =
    input * prices.input +
    output * prices.output +
    cacheWrite * prices.cacheWrite +
    cacheRead * prices.cacheRead;
  summary.cost += costInMillionTokens / 1_000_000;
}

function addTo(total, summary) {
  total.activeMinutes += summary.activeMinutes;
  total.inputTokens += summary.inputTokens;
  total.outputTokens += summary.outputTokens;
  total.cacheWriteTokens += summary.cacheWriteTokens;
  total.cacheReadTokens += summary.cacheReadTokens;
  total.cost += summary.cost;
}

// ---------------------------------------------------------------------------
// Output

function printHeader(options) {
  console.log(`logs: ${options.logDir}`);
  if (options.since) {
    console.log(`since: ${options.since.toISOString()}`);
  }
  if (options.until) {
    console.log(`until: ${options.until.toISOString()}`);
  }
  console.log('session | model | start..end (UTC) | active min | input | output | cache write | cache read | cost');
}

function printSessionRow(fileName, summary) {
  const sessionId = fileName.slice(0, 8);
  const models = [...summary.models].join(',');
  const start = summary.firstTime.toISOString().slice(0, 16);
  const end = summary.lastTime.toISOString().slice(11, 16);
  console.log(
    [
      sessionId,
      models,
      `${start}..${end}`,
      summary.activeMinutes.toFixed(0),
      ...tokenColumns(summary),
      formatCost(summary.cost),
    ].join(' | '),
  );
}

function printTotalRow(total) {
  const hours = (total.activeMinutes / 60).toFixed(1);
  console.log(
    [
      'TOTAL',
      '',
      '',
      `${total.activeMinutes.toFixed(0)} min (${hours} h)`,
      ...tokenColumns(total),
      formatCost(total.cost),
    ].join(' | '),
  );
}

function tokenColumns(summary) {
  return [
    formatTokens(summary.inputTokens),
    formatTokens(summary.outputTokens),
    formatTokens(summary.cacheWriteTokens),
    formatTokens(summary.cacheReadTokens),
  ];
}

function formatTokens(count) {
  if (count >= 1_000_000) {
    return `${(count / 1_000_000).toFixed(2)}M`;
  }
  if (count >= 1_000) {
    return `${(count / 1_000).toFixed(0)}k`;
  }
  return String(count);
}

function formatCost(cost) {
  return `$${cost.toFixed(2)}`;
}

main();
