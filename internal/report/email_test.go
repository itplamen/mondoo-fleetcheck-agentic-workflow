package report

import (
	"bytes"
	"encoding/base64"
	"io"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net/mail"
	"reflect"
	"strings"
	"testing"

	"github.com/mondoo-community/fleetcheck/internal/patchplan"
)

// bodyLines splits a body into lines. It accepts CRLF and one final new line.
func bodyLines(body string) []string {
	body = strings.ReplaceAll(body, "\r\n", "\n")
	return strings.Split(strings.TrimSuffix(body, "\n"), "\n")
}

func TestBody(t *testing.T) {
	const (
		planURL     = "http://localhost:8080/v1/reports/1/patch-plan.csv"
		findingsURL = "http://localhost:8080/v1/reports/1/findings.zip"
	)
	sixActions := []patchplan.Action{
		{Rank: 1, PackageName: "openssl", TargetVersion: "3.0.15", MaxCVSS: 9.8, ProductionAssets: 2, Assets: 4},
		{Rank: 2, PackageName: "containerd", TargetVersion: "1.10.0", MaxCVSS: 9.1, ProductionAssets: 1, Assets: 3},
		{Rank: 3, PackageName: "curl", TargetVersion: "8.11.1", MaxCVSS: 7, ProductionAssets: 1, Assets: 2},
		{Rank: 4, PackageName: "nginx", TargetVersion: "1.26.2", MaxCVSS: 6.5, ProductionAssets: 0, Assets: 2},
		{Rank: 5, PackageName: "zlib", TargetVersion: "1.3.1", MaxCVSS: 5.9, ProductionAssets: 0, Assets: 1},
		{Rank: 6, PackageName: "bash", TargetVersion: "5.2.37", MaxCVSS: 4.3, ProductionAssets: 0, Assets: 1},
	}

	cases := []struct {
		name    string
		summary Summary
		// wantLines are all lines of the body, when not nil.
		wantLines []string
		// mustHave are lines that the body must have.
		mustHave []string
		// mustNotHavePrefix are prefixes that no line may have.
		mustNotHavePrefix []string
	}{
		{
			name: "TC-3 6 actions give the totals, lines 1. to 5. and both URLs",
			summary: Summary{
				Date: "2026-12-07", Actions: sixActions, Findings: 10, Assets: 4,
				PatchPlanURL: planURL, FindingsURL: findingsURL,
			},
			wantLines: []string{
				"Fleetcheck weekly report 2026-12-07",
				"",
				"Totals: 6 actions, 10 findings, 4 assets.",
				"",
				"Top actions:",
				"1. openssl 3.0.15: CVSS 9.8, 2 production assets, 4 assets",
				"2. containerd 1.10.0: CVSS 9.1, 1 production assets, 3 assets",
				"3. curl 8.11.1: CVSS 7.0, 1 production assets, 2 assets",
				"4. nginx 1.26.2: CVSS 6.5, 0 production assets, 2 assets",
				"5. zlib 1.3.1: CVSS 5.9, 0 production assets, 1 assets",
				"",
				"Patch plan: " + planURL,
				"All findings: " + findingsURL,
				"The files are available for 7 days.",
			},
			mustNotHavePrefix: []string{"6."},
		},
		{
			name: "TC-3 no actions give No findings.",
			summary: Summary{
				Date: "2026-12-07", Actions: nil, Findings: 0, Assets: 0,
				PatchPlanURL: planURL, FindingsURL: findingsURL,
			},
			mustHave:          []string{"No findings."},
			mustNotHavePrefix: []string{"1."},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			body := Body(tc.summary)
			lines := bodyLines(body)
			if tc.wantLines != nil && !reflect.DeepEqual(lines, tc.wantLines) {
				t.Errorf("Body lines =\n%q\nwant\n%q", lines, tc.wantLines)
			}
			for _, want := range tc.mustHave {
				found := false
				for _, l := range lines {
					if l == want {
						found = true
					}
				}
				if !found {
					t.Errorf("Body has no line %q; body %q", want, body)
				}
			}
			for _, prefix := range tc.mustNotHavePrefix {
				for _, l := range lines {
					if strings.HasPrefix(l, prefix) {
						t.Errorf("Body has line %q, want no line that starts with %q", l, prefix)
					}
				}
			}
		})
	}
}

// rawPart is one part of a multipart message, not decoded.
type rawPart struct {
	header map[string][]string
	data   []byte
}

func (p rawPart) get(key string) string {
	if v := p.header[key]; len(v) > 0 {
		return v[0]
	}
	return ""
}

func TestEncode(t *testing.T) {
	zipData := make([]byte, 300)
	for i := range zipData {
		zipData[i] = byte(i)
	}

	cases := []struct {
		name string
		msg  Message
	}{
		{
			name: "TC-4 2 To, a body and 2 attachments give a MIME message that net/mail and mime/multipart read",
			msg: Message{
				From:    "fleetcheck@localhost",
				To:      []string{"lead@northwind.example", "ops@northwind.example"},
				Subject: "Fleetcheck weekly report 2026-12-07",
				Body: "Fleetcheck weekly report 2026-12-07\n\nTotals: 1 actions, 3 findings, 3 assets.\n" +
					"Patch plan: http://localhost:8080/v1/reports/1/patch-plan.csv?a=b\n" +
					"Größe: a long line that is longer than the 76 characters of a quoted-printable line, so it breaks.\n",
				Attachments: []Attachment{
					{Name: "patch-plan.csv", ContentType: "text/csv; charset=utf-8", Data: []byte("Rank,PackageName\r\n1,containerd\r\n")},
					{Name: "findings.zip", ContentType: "application/zip", Data: zipData},
				},
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			raw, err := Encode(tc.msg)
			if err != nil {
				t.Fatalf("Encode: %v", err)
			}
			msg, err := mail.ReadMessage(bytes.NewReader(raw))
			if err != nil {
				t.Fatalf("mail.ReadMessage: %v; message %q", err, raw)
			}

			// Headers.
			from, err := msg.Header.AddressList("From")
			if err != nil || len(from) != 1 || from[0].Address != tc.msg.From {
				t.Errorf("From = %v (error %v), want %q", from, err, tc.msg.From)
			}
			to, err := msg.Header.AddressList("To")
			if err != nil {
				t.Errorf("To header %q: %v", msg.Header.Get("To"), err)
			}
			var toAddrs []string
			for _, a := range to {
				toAddrs = append(toAddrs, a.Address)
			}
			if !reflect.DeepEqual(toAddrs, tc.msg.To) {
				t.Errorf("To = %q, want %q", toAddrs, tc.msg.To)
			}
			if got := msg.Header.Get("Subject"); got != tc.msg.Subject {
				t.Errorf("Subject = %q, want %q", got, tc.msg.Subject)
			}
			if _, err := msg.Header.Date(); err != nil {
				t.Errorf("Date header %q: %v", msg.Header.Get("Date"), err)
			}
			if got := msg.Header.Get("MIME-Version"); got != "1.0" {
				t.Errorf("MIME-Version = %q, want %q", got, "1.0")
			}
			mediaType, params, err := mime.ParseMediaType(msg.Header.Get("Content-Type"))
			if err != nil || mediaType != "multipart/mixed" || params["boundary"] == "" {
				t.Fatalf("Content-Type = %q (error %v), want multipart/mixed with a boundary", msg.Header.Get("Content-Type"), err)
			}

			// Parts.
			var parts []rawPart
			mr := multipart.NewReader(msg.Body, params["boundary"])
			for {
				p, err := mr.NextRawPart()
				if err == io.EOF {
					break
				}
				if err != nil {
					t.Fatalf("read part %d: %v", len(parts)+1, err)
				}
				data, err := io.ReadAll(p)
				if err != nil {
					t.Fatalf("read part %d data: %v", len(parts)+1, err)
				}
				parts = append(parts, rawPart{header: p.Header, data: data})
			}
			if len(parts) != 3 {
				t.Fatalf("got %d parts, want 3", len(parts))
			}

			// Part 1: the body, quoted-printable.
			body := parts[0]
			bt, bp, err := mime.ParseMediaType(body.get("Content-Type"))
			if err != nil || bt != "text/plain" || !strings.EqualFold(bp["charset"], "utf-8") {
				t.Errorf("part 1 Content-Type = %q (error %v), want text/plain; charset=utf-8", body.get("Content-Type"), err)
			}
			if cte := body.get("Content-Transfer-Encoding"); !strings.EqualFold(cte, "quoted-printable") {
				t.Errorf("part 1 Content-Transfer-Encoding = %q, want quoted-printable", cte)
			}
			decoded, err := io.ReadAll(quotedprintable.NewReader(bytes.NewReader(body.data)))
			if err != nil {
				t.Errorf("part 1 decode quoted-printable: %v", err)
			}
			if got := strings.ReplaceAll(string(decoded), "\r\n", "\n"); got != tc.msg.Body {
				t.Errorf("part 1 body = %q, want %q", got, tc.msg.Body)
			}

			// Parts 2 and 3: the attachments, base64.
			for i, a := range tc.msg.Attachments {
				p := parts[i+1]
				if cte := p.get("Content-Transfer-Encoding"); !strings.EqualFold(cte, "base64") {
					t.Errorf("part %d Content-Transfer-Encoding = %q, want base64", i+2, cte)
				}
				disp, dp, err := mime.ParseMediaType(p.get("Content-Disposition"))
				if err != nil || disp != "attachment" || dp["filename"] != a.Name {
					t.Errorf("part %d Content-Disposition = %q (error %v), want attachment; filename=%q", i+2, p.get("Content-Disposition"), err, a.Name)
				}
				data, err := io.ReadAll(base64.NewDecoder(base64.StdEncoding, bytes.NewReader(p.data)))
				if err != nil {
					t.Errorf("part %d decode base64: %v", i+2, err)
				}
				if !bytes.Equal(data, a.Data) {
					t.Errorf("part %d data = %q, want %q", i+2, data, a.Data)
				}
			}
		})
	}
}
