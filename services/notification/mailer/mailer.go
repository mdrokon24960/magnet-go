// Package mailer provides an SMTP email sender with HTML template support.
package mailer

import (
	"bytes"
	"crypto/tls"
	"fmt"
	"html/template"
	"net"
	"net/mail"
	"net/smtp"
	"time"
)

// Config holds SMTP connection parameters.
type Config struct {
	Host     string
	Port     int
	User     string
	Password string
	// From is the RFC 5322 address used in the From header.
	// Accepts both bare ("user@host") and display-name ("Name <user@host>") formats.
	From string
	TLS  bool // true = SMTPS (port 465); false = STARTTLS / plain (port 587)
}

// Mailer sends transactional emails via SMTP.
type Mailer struct {
	cfg      Config
	fromAddr string // bare email extracted from cfg.From for SMTP envelope
}

// New creates a Mailer from config.
func New(cfg Config) *Mailer {
	// Extract the bare email address for the SMTP MAIL FROM envelope.
	// smtp.SendMail rejects display-name format ("Name <addr>") in the from arg.
	bare := cfg.From
	if addr, err := mail.ParseAddress(cfg.From); err == nil {
		bare = addr.Address
	}
	return &Mailer{cfg: cfg, fromAddr: bare}
}

// Message represents an outgoing email.
type Message struct {
	To      string
	Subject string
	// HTMLBody takes precedence; if empty TextBody is sent.
	HTMLBody string
	TextBody string
}

// Send delivers a Message synchronously.
func (m *Mailer) Send(msg Message) error {
	addr := fmt.Sprintf("%s:%d", m.cfg.Host, m.cfg.Port)
	body := buildMIME(m.cfg.From, msg) // display-name From goes in the header

	if m.cfg.TLS {
		return m.sendTLS(addr, body, msg.To)
	}
	return m.sendPlain(addr, body, msg.To)
}

// sendPlain uses SMTP with STARTTLS (port 587 / 25).
func (m *Mailer) sendPlain(addr string, body []byte, to string) error {
	var auth smtp.Auth
	if m.cfg.User != "" {
		auth = smtp.PlainAuth("", m.cfg.User, m.cfg.Password, m.cfg.Host)
	}
	// fromAddr is the bare email – required by smtp.SendMail's MAIL FROM command.
	return smtp.SendMail(addr, auth, m.fromAddr, []string{to}, body)
}

// sendTLS opens a direct TLS connection (SMTPS, port 465).
func (m *Mailer) sendTLS(addr string, body []byte, to string) error {
	tlsCfg := &tls.Config{ServerName: m.cfg.Host}
	conn, err := tls.Dial("tcp", addr, tlsCfg)
	if err != nil {
		return fmt.Errorf("tls dial: %w", err)
	}
	host, _, _ := net.SplitHostPort(addr)
	c, err := smtp.NewClient(conn, host)
	if err != nil {
		return fmt.Errorf("smtp client: %w", err)
	}
	defer c.Close()

	if m.cfg.User != "" {
		auth := smtp.PlainAuth("", m.cfg.User, m.cfg.Password, m.cfg.Host)
		if err := c.Auth(auth); err != nil {
			return fmt.Errorf("smtp auth: %w", err)
		}
	}
	if err := c.Mail(m.fromAddr); err != nil { // bare address for envelope
		return err
	}
	if err := c.Rcpt(to); err != nil {
		return err
	}
	wc, err := c.Data()
	if err != nil {
		return err
	}
	defer wc.Close()
	_, err = wc.Write(body)
	return err
}

// buildMIME constructs a minimal RFC 2822 MIME message.
// from can be a display-name address ("Name <user@host>") — it goes in the header only.
func buildMIME(from string, msg Message) []byte {
	var buf bytes.Buffer
	buf.WriteString("MIME-Version: 1.0\r\n")
	buf.WriteString(fmt.Sprintf("From: %s\r\n", from))
	buf.WriteString(fmt.Sprintf("To: %s\r\n", msg.To))
	buf.WriteString(fmt.Sprintf("Subject: %s\r\n", msg.Subject))
	buf.WriteString(fmt.Sprintf("Date: %s\r\n", time.Now().Format(time.RFC1123Z)))

	if msg.HTMLBody != "" {
		buf.WriteString("Content-Type: text/html; charset=UTF-8\r\n")
		buf.WriteString("\r\n")
		buf.WriteString(msg.HTMLBody)
	} else {
		buf.WriteString("Content-Type: text/plain; charset=UTF-8\r\n")
		buf.WriteString("\r\n")
		buf.WriteString(msg.TextBody)
	}
	return buf.Bytes()
}

// RenderTemplate parses and executes an HTML template string with data.
func RenderTemplate(tmplStr string, data any) (string, error) {
	t, err := template.New("email").Parse(tmplStr)
	if err != nil {
		return "", err
	}
	var buf bytes.Buffer
	if err := t.Execute(&buf, data); err != nil {
		return "", err
	}
	return buf.String(), nil
}
