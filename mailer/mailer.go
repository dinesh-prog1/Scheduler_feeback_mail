package mailer

import (
	"crypto/tls"
	"fmt"
	"net"
	"net/smtp"
)

type EmailSender interface {
	SendFeedbackRequest(to, companyName, feedbackLink, serviceName string) error
	Send(to, subject, body string) error
}

type smtpMailer struct {
	Host     string
	Port     string
	Username string
	Password string
	From     string
}

func New(host, port, user, pass, from string) EmailSender {
	return &smtpMailer{Host: host, Port: port, Username: user, Password: pass, From: from}
}

// SendFeedbackRequest sends a professional feedback request email with a link and service name
func (m *smtpMailer) SendFeedbackRequest(to, companyName, feedbackLink, serviceName string) error {
	subject := fmt.Sprintf("%s - We value your feedback on %s", companyName, serviceName)
	body := fmt.Sprintf(`Dear %s,

Thank you for your business. We value your feedback on our %s service and would like to hear about your experience.

Please take a few minutes to share your feedback by clicking the link below:

%s

This feedback form will only take approximately 2-3 minutes to complete.

We appreciate your time and valuable input.

Best regards,
Service Feedback Team`, companyName, serviceName, feedbackLink)

	return m.Send(to, subject, body)
}

func (m *smtpMailer) Send(to, subject, body string) error {
	addr := m.Host + ":" + m.Port
	msg := "From: " + m.From + "\r\n" +
		"To: " + to + "\r\n" +
		"Subject: " + subject + "\r\n" +
		"Content-Type: text/plain; charset=utf-8\r\n" +
		"\r\n" +
		body

	// For Gmail and other providers using TLS on port 587
	if m.Port == "587" {
		return m.sendWithTLS(addr, m.From, []string{to}, []byte(msg))
	}

	// For direct SSL/TLS on port 465
	if m.Port == "465" {
		return m.sendWithSSL(addr, m.From, []string{to}, []byte(msg))
	}

	// Fallback to plain SMTP (port 25)
	auth := smtp.PlainAuth("", m.Username, m.Password, m.Host)
	return smtp.SendMail(addr, auth, m.From, []string{to}, []byte(msg))
}

// sendWithTLS sends mail using STARTTLS (port 587 - typical for Gmail)
func (m *smtpMailer) sendWithTLS(addr, from string, to []string, msg []byte) error {
	conn, err := net.Dial("tcp", addr)
	if err != nil {
		return err
	}
	defer conn.Close()

	client, err := smtp.NewClient(conn, m.Host)
	if err != nil {
		return err
	}
	defer client.Close()

	// Initiate TLS
	tlsConfig := &tls.Config{ServerName: m.Host}
	if err := client.StartTLS(tlsConfig); err != nil {
		return err
	}

	// Authenticate
	auth := smtp.PlainAuth("", m.Username, m.Password, m.Host)
	if err := client.Auth(auth); err != nil {
		return err
	}

	// Send email
	if err := client.Mail(from); err != nil {
		return err
	}
	for _, addr := range to {
		if err := client.Rcpt(addr); err != nil {
			return err
		}
	}
	w, err := client.Data()
	if err != nil {
		return err
	}
	_, err = w.Write(msg)
	if err != nil {
		return err
	}
	err = w.Close()
	if err != nil {
		return err
	}
	return client.Quit()
}

// sendWithSSL sends mail using direct SSL/TLS (port 465 - implicit TLS)
func (m *smtpMailer) sendWithSSL(addr, from string, to []string, msg []byte) error {
	tlsConfig := &tls.Config{ServerName: m.Host}
	conn, err := tls.Dial("tcp", addr, tlsConfig)
	if err != nil {
		return err
	}
	defer conn.Close()

	client, err := smtp.NewClient(conn, m.Host)
	if err != nil {
		return err
	}
	defer client.Close()

	// Authenticate
	auth := smtp.PlainAuth("", m.Username, m.Password, m.Host)
	if err := client.Auth(auth); err != nil {
		return err
	}

	// Send email
	if err := client.Mail(from); err != nil {
		return err
	}
	for _, addr := range to {
		if err := client.Rcpt(addr); err != nil {
			return err
		}
	}
	w, err := client.Data()
	if err != nil {
		return err
	}
	_, err = w.Write(msg)
	if err != nil {
		return err
	}
	err = w.Close()
	if err != nil {
		return err
	}
	return client.Quit()
}

// Simple wrapper to build subject/body
func BuildFeedbackEmail(companyName, feedbackType string) (string, string) {
	subject := fmt.Sprintf("%s - We value your feedback", companyName)
	body := fmt.Sprintf("Hello %s,\n\nPlease let us know your feedback (type=%s).\n\nThanks,\nSupport team", companyName, feedbackType)
	return subject, body
}
