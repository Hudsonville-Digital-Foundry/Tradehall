package mails

import (
	"fmt"

	"go.laravel.com/mail"
)

type Invitation struct {
	Name      string
	Business  string
	InvitedBy string
	URL       string
}

func (m Invitation) Build() mail.Message {
	return mail.Message{
		Subject: fmt.Sprintf("You're invited to %s", m.Business),
		View:    "mails.invitation",
		Data:    m,
	}
}
