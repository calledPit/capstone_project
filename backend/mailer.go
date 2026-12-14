package main

import (
	"crypto/tls"
	"errors"
	"fmt"
	"mime"
	"net"
	"net/smtp"
	"strconv"
	"strings"
	"time"
)

// sendEmail mengirim email teks lewat server SMTP sesuai konfigurasi.
// Keamanan: "ssl" (TLS sejak awal, umumnya port 465), "starttls" (umumnya 587), "none".
func sendEmail(c SMTPConfig, to, subject, body string) error {
	addr := net.JoinHostPort(c.Host, strconv.Itoa(c.Port))
	dialer := &net.Dialer{Timeout: 10 * time.Second}
	tlsCfg := &tls.Config{ServerName: c.Host, MinVersion: tls.VersionTLS12}

	var conn net.Conn
	var err error
	if c.Security == "ssl" {
		conn, err = tls.DialWithDialer(dialer, "tcp", addr, tlsCfg)
	} else {
		conn, err = dialer.Dial("tcp", addr)
	}
	if err != nil {
		return fmt.Errorf("tidak dapat terhubung ke %s (periksa host, port, dan jenis keamanan)", addr)
	}
	_ = conn.SetDeadline(time.Now().Add(30 * time.Second))

	cl, err := smtp.NewClient(conn, c.Host)
	if err != nil {
		conn.Close()
		return fmt.Errorf("server bukan server SMTP atau jenis keamanan tidak sesuai")
	}
	defer cl.Close()

	if c.Security == "starttls" {
		if ok, _ := cl.Extension("STARTTLS"); !ok {
			return errors.New("server tidak mendukung STARTTLS, coba pilih SSL/TLS")
		}
		if err := cl.StartTLS(tlsCfg); err != nil {
			return errors.New("gagal mengaktifkan STARTTLS: " + err.Error())
		}
	}
	if c.Username != "" {
		if err := cl.Auth(smtp.PlainAuth("", c.Username, c.Password, c.Host)); err != nil {
			return errors.New("login SMTP gagal, periksa username dan password (Gmail memerlukan App Password)")
		}
	}
	if err := cl.Mail(c.From); err != nil {
		return errors.New("alamat pengirim ditolak server: " + err.Error())
	}
	if err := cl.Rcpt(to); err != nil {
		return errors.New("alamat tujuan ditolak server: " + err.Error())
	}
	wc, err := cl.Data()
	if err != nil {
		return errors.New("server menolak pengiriman: " + err.Error())
	}

	from := c.From
	if c.FromName != "" {
		from = mime.QEncoding.Encode("utf-8", c.FromName) + " <" + c.From + ">"
	}
	var msg strings.Builder
	fmt.Fprintf(&msg, "From: %s\r\nTo: %s\r\nSubject: %s\r\nDate: %s\r\n", from, to,
		mime.QEncoding.Encode("utf-8", subject), time.Now().Format(time.RFC1123Z))
	msg.WriteString("MIME-Version: 1.0\r\nContent-Type: text/plain; charset=utf-8\r\nContent-Transfer-Encoding: 8bit\r\n\r\n")
	msg.WriteString(strings.ReplaceAll(body, "\n", "\r\n"))

	if _, err := wc.Write([]byte(msg.String())); err != nil {
		return errors.New("gagal mengirim isi email")
	}
	if err := wc.Close(); err != nil {
		return errors.New("server menolak email: " + err.Error())
	}
	return cl.Quit()
}
