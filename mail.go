package main

import (
	"crypto/tls"
	"fmt"
	"mime"
	"net"
	netmail "net/mail"
	"net/smtp"
	"strings"
	"time"

	"github.com/Dschonas04/baukasten/web"
)

// Mailer schickt Antworten an die meldende Person. Ohne TICKETR_SMTP gibt es
// keinen, und die Oberfläche bietet das Senden nicht an.
type Mailer struct {
	server, nutzer, kennwort, absender string
}

func neuerMailer() *Mailer {
	s := web.Umgebung("TICKETR_SMTP", "")
	if s == "" {
		return nil
	}
	m := &Mailer{server: s, nutzer: web.Umgebung("TICKETR_SMTP_NUTZER", ""),
		kennwort: web.Umgebung("TICKETR_SMTP_KENNWORT", ""), absender: web.Umgebung("TICKETR_ABSENDER", "")}
	if m.absender == "" {
		m.absender = m.nutzer
	}
	return m
}

func (m *Mailer) senden(an, betreff, text string) error {
	if strings.ContainsAny(an, "\r\n") || strings.ContainsAny(betreff, "\r\n") {
		return fmt.Errorf("ungültige Adresse oder Betreff")
	}
	// Nur eine einzelne, gültige Adresse; Anzeigenamen und Listen fallen weg.
	// Den Text schützt der DATA-Schreiber von net/smtp (Punkt am Zeilenanfang wird verdoppelt).
	ziel, err := netmail.ParseAddress(an)
	if err != nil {
		return fmt.Errorf("ungültige Adresse: %w", err)
	}
	an = ziel.Address
	host, _, err := net.SplitHostPort(m.server)
	if err != nil {
		return err
	}
	var auth smtp.Auth
	if m.nutzer != "" {
		auth = smtp.PlainAuth("", m.nutzer, m.kennwort, host)
	}
	nachricht := "From: " + m.absender + "\r\n" +
		"To: " + an + "\r\n" +
		"Subject: " + mime.QEncoding.Encode("utf-8", betreff) + "\r\n" +
		"Date: " + time.Now().Format(time.RFC1123Z) + "\r\n" +
		"MIME-Version: 1.0\r\nContent-Type: text/plain; charset=utf-8\r\nContent-Transfer-Encoding: 8bit\r\n\r\n" +
		zeilenEnden(text) + "\r\n"
	// Von Hand statt smtp.SendMail: das hat keine Zeitgrenze.
	verbindung, err := net.DialTimeout("tcp", m.server, 15*time.Second)
	if err != nil {
		return err
	}
	defer verbindung.Close()
	if err := verbindung.SetDeadline(time.Now().Add(time.Minute)); err != nil {
		return err
	}
	c, err := smtp.NewClient(verbindung, host)
	if err != nil {
		return err
	}
	defer c.Close()
	if ok, _ := c.Extension("STARTTLS"); ok {
		if err := c.StartTLS(&tls.Config{ServerName: host, MinVersion: tls.VersionTLS12}); err != nil {
			return err
		}
	}
	if auth != nil {
		if err := c.Auth(auth); err != nil {
			return err
		}
	}
	if err := c.Mail(m.adresse()); err != nil {
		return err
	}
	if err := c.Rcpt(an); err != nil {
		return err
	}
	w, err := c.Data()
	if err != nil {
		return err
	}
	if _, err := w.Write([]byte(nachricht)); err != nil {
		return err
	}
	if err := w.Close(); err != nil {
		return err
	}
	return c.Quit()
}

// adresse ist der Absender ohne Anzeigenamen.
func (m *Mailer) adresse() string {
	if a, err := netmail.ParseAddress(m.absender); err == nil {
		return a.Address
	}
	return m.absender
}

// zeilenEnden macht aus jedem Zeilenende CRLF. Einzelne CR fallen weg: SMTP
// kennt nur CRLF, und ein loses CR (etwa "\r.\r") könnte ein Mailserver
// anders lesen als der nächste (SMTP-Schmuggel).
func zeilenEnden(text string) string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "")
	return strings.ReplaceAll(text, "\n", "\r\n")
}
