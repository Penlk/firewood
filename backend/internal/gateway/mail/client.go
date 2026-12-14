package mail

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"mime"
	"net"
	"net/mail"
	"net/smtp"
	"strings"
	"time"

	"github.com/Penlk/firewood/backend/internal/domain/checkout"
)

type Client struct{ addr, from string }

func New(addr, from string) *Client { return &Client{addr: addr, from: from} }

func money(amount int64) string { return fmt.Sprintf("%d,%02d ₽", amount/100, amount%100) }

func message(from string, r checkout.Receipt) string {
	var text strings.Builder
	fmt.Fprintf(&text, "From: Firewood <%s>\r\nTo: %s\r\n", from, r.Customer.Email)
	fmt.Fprintf(&text, "Date: %s\r\nMessage-ID: <%s@firewood.test>\r\n", r.CreatedAt.Format(time.RFC1123Z), r.ID)
	fmt.Fprintf(&text, "Subject: %s\r\n", mime.QEncoding.Encode("utf-8", "Firewood — заказ "+r.ID))
	text.WriteString("MIME-Version: 1.0\r\nContent-Type: text/plain; charset=UTF-8\r\nContent-Transfer-Encoding: 8bit\r\n\r\n")
	fmt.Fprintf(&text, "Здравствуйте, %s!\r\n\r\nЗаказ %s\r\n", r.Customer.Name, r.ID)
	for _, item := range r.Items {
		fmt.Fprintf(&text, "%s × %d — %s\r\n", item.Title, item.Quantity, money(item.Subtotal))
	}
	fmt.Fprintf(&text, "\r\nСумма за товары: %s\r\n", money(r.TotalPrice))
	if p := r.Delivery.PickupLocation; p != nil {
		fmt.Fprintf(&text, "Самовывоз: %s, %s\r\n", p.Title, p.Address)
	} else {
		fmt.Fprintf(&text, "Доставка: %s\r\n", r.Delivery.Address)
		if zone := r.Delivery.Zone; zone != nil {
			fmt.Fprintf(&text, "Зона доставки: %s\r\n", zone.Name)
			if zone.Price != nil && r.TotalWithDelivery != nil {
				fmt.Fprintf(&text, "Стоимость доставки: %s\r\n", money(*zone.Price))
				fmt.Fprintf(&text, "Итого с доставкой: %s\r\n", money(*r.TotalWithDelivery))
			} else {
				text.WriteString("Стоимость доставки по договорённости.\r\n")
			}
		} else if r.Delivery.Point != nil {
			text.WriteString("Адрес вне зон доставки. Возможность и стоимость доставки уточним отдельно.\r\n")
		}
	}
	return text.String()
}

func (c *Client) Send(ctx context.Context, payload json.RawMessage) error {
	var r checkout.Receipt
	if err := json.Unmarshal(payload, &r); err != nil {
		return err
	}
	for _, address := range []string{c.from, r.Customer.Email} {
		parsed, err := mail.ParseAddress(address)
		if err != nil || parsed.Address != address || strings.ContainsAny(address, "\r\n") {
			return errors.New("invalid email")
		}
	}
	host, _, err := net.SplitHostPort(c.addr)
	if err != nil {
		return err
	}
	conn, err := (&net.Dialer{Timeout: 4 * time.Second}).DialContext(ctx, "tcp", c.addr)
	if err != nil {
		return err
	}
	defer conn.Close()
	if deadline, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(deadline)
	}
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	defer stop()
	client, err := smtp.NewClient(conn, host)
	if err != nil {
		return err
	}
	defer client.Close()
	if err = client.Mail(c.from); err != nil {
		return err
	}
	if err = client.Rcpt(r.Customer.Email); err != nil {
		return err
	}
	writer, err := client.Data()
	if err != nil {
		return err
	}
	if _, err = writer.Write([]byte(message(c.from, r))); err != nil {
		return err
	}
	return writer.Close()
}
