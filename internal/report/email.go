package report

import (
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net/smtp"
	"net/textproto"
	"strings"
	"time"

	"github.com/mondoo-community/fleetcheck/internal/patchplan"
)

// topActions is the number of actions that the email body lists.
const topActions = 5

// Summary is the content of the email body.
type Summary struct {
	Date                      string
	Actions                   []patchplan.Action
	Findings, Assets          int
	PatchPlanURL, FindingsURL string
}

// Body gives the plain text body of the email.
func Body(s Summary) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Fleetcheck weekly report %s\n\n", s.Date)
	fmt.Fprintf(&b, "Totals: %d actions, %d findings, %d assets.\n\n", len(s.Actions), s.Findings, s.Assets)
	b.WriteString("Top actions:\n")
	if len(s.Actions) == 0 {
		b.WriteString("No findings.\n")
	}
	for i, a := range s.Actions {
		if i == topActions {
			break
		}
		fmt.Fprintf(&b, "%d. %s %s: CVSS %.1f, %d production assets, %d assets\n",
			a.Rank, a.PackageName, a.TargetVersion, a.MaxCVSS, a.ProductionAssets, a.Assets)
	}
	fmt.Fprintf(&b, "\nPatch plan: %s\n", s.PatchPlanURL)
	fmt.Fprintf(&b, "All findings: %s\n", s.FindingsURL)
	b.WriteString("The files are available for 7 days.\n")
	return b.String()
}

// Attachment is one file of an email.
type Attachment struct {
	Name, ContentType string
	Data              []byte
}

// Message is one email.
type Message struct {
	From          string
	To            []string
	Subject, Body string
	Attachments   []Attachment
}

// Encode gives the MIME message of m.
func Encode(m Message) ([]byte, error) {
	// A new line in a header value would let the value add other headers.
	headers := []string{m.From, m.Subject}
	headers = append(headers, m.To...)
	for _, a := range m.Attachments {
		headers = append(headers, a.ContentType)
		if strings.ContainsAny(a.Name, `"`) {
			return nil, fmt.Errorf("encode message: attachment name %q has a quote", a.Name)
		}
		headers = append(headers, a.Name)
	}
	for _, h := range headers {
		if strings.ContainsAny(h, "\r\n") {
			return nil, fmt.Errorf("encode message: header value %q has a new line", h)
		}
	}

	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fmt.Fprintf(&buf, "From: %s\r\n", m.From)
	fmt.Fprintf(&buf, "To: %s\r\n", strings.Join(m.To, ", "))
	fmt.Fprintf(&buf, "Subject: %s\r\n", mime.QEncoding.Encode("utf-8", m.Subject))
	fmt.Fprintf(&buf, "Date: %s\r\n", time.Now().Format(time.RFC1123Z))
	fmt.Fprint(&buf, "MIME-Version: 1.0\r\n")
	fmt.Fprintf(&buf, "Content-Type: multipart/mixed; boundary=%s\r\n\r\n", mw.Boundary())

	part, err := mw.CreatePart(textproto.MIMEHeader{
		"Content-Type":              {"text/plain; charset=utf-8"},
		"Content-Transfer-Encoding": {"quoted-printable"},
	})
	if err != nil {
		return nil, fmt.Errorf("create body part: %w", err)
	}
	qp := quotedprintable.NewWriter(part)
	if _, err := qp.Write([]byte(m.Body)); err != nil {
		return nil, fmt.Errorf("write body part: %w", err)
	}
	if err := qp.Close(); err != nil {
		return nil, fmt.Errorf("close body part: %w", err)
	}

	for _, a := range m.Attachments {
		part, err := mw.CreatePart(textproto.MIMEHeader{
			"Content-Type":              {a.ContentType},
			"Content-Transfer-Encoding": {"base64"},
			"Content-Disposition":       {fmt.Sprintf(`attachment; filename="%s"`, a.Name)},
		})
		if err != nil {
			return nil, fmt.Errorf("create part %s: %w", a.Name, err)
		}
		if err := writeBase64(part, a.Data); err != nil {
			return nil, fmt.Errorf("write part %s: %w", a.Name, err)
		}
	}
	if err := mw.Close(); err != nil {
		return nil, fmt.Errorf("close message: %w", err)
	}
	return buf.Bytes(), nil
}

// writeBase64 writes data as base64, in lines of 76 characters.
func writeBase64(w io.Writer, data []byte) error {
	encoded := base64.StdEncoding.EncodeToString(data)
	for len(encoded) > 0 {
		n := min(76, len(encoded))
		if _, err := io.WriteString(w, encoded[:n]+"\r\n"); err != nil {
			return err
		}
		encoded = encoded[n:]
	}
	return nil
}

// Sender sends an email.
type Sender interface {
	Send(ctx context.Context, m Message) error
}

// SMTPSender sends an email to an SMTP server, with no authentication.
type SMTPSender struct {
	Addr string
}

// Send sends m with smtp.SendMail. smtp.SendMail does not take a context, so
// Send checks ctx only before it connects.
func (s SMTPSender) Send(ctx context.Context, m Message) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("send email: %w", err)
	}
	raw, err := Encode(m)
	if err != nil {
		return err
	}
	if err := smtp.SendMail(s.Addr, nil, m.From, m.To, raw); err != nil {
		return fmt.Errorf("send email to %s: %w", s.Addr, err)
	}
	return nil
}
