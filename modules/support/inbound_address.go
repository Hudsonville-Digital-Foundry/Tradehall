package support

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"go.laravel.com/crypt"
)

// replyToken signs a ticket and the person an email went to into the reply address, such as
// support+t42-u7-0f1e2d3c4b5a6978@example.com. A reply to it lands on that ticket as that person,
// and only someone who received the email knows the address.
func replyToken(ctx context.Context, ticketID, userID int64) (string, error) {
	signature, err := tokenSignature(ctx, ticketID, userID)
	if err != nil {
		return "", err
	}

	return fmt.Sprintf("t%d-u%d-%s", ticketID, userID, signature), nil
}

func tokenSignature(ctx context.Context, ticketID, userID int64) (string, error) {
	encrypter, err := crypt.From(ctx)
	if err != nil {
		return "", err
	}

	mac := hmac.New(sha256.New, encrypter.Keys()[0])
	fmt.Fprintf(mac, "support.reply:%d:%d", ticketID, userID)

	return hex.EncodeToString(mac.Sum(nil))[:16], nil
}

// ReplyAddress is the address a ticket email to this person should be answered at.
func ReplyAddress(ctx context.Context, inbound string, ticketID, userID int64) (string, error) {
	local, domain, ok := strings.Cut(inbound, "@")
	if !ok {
		return "", fmt.Errorf("support: SUPPORT_INBOUND_ADDRESS %q isn't an email address", inbound)
	}

	token, err := replyToken(ctx, ticketID, userID)
	if err != nil {
		return "", err
	}

	return local + "+" + token + "@" + domain, nil
}

var tokenPattern = regexp.MustCompile(`^t(\d+)-u(\d+)-([0-9a-f]{16})$`)

// tokenIn finds a valid reply token among the recipients, and returns the ticket and person it
// names.
func tokenIn(ctx context.Context, inbound string, recipients []string) (ticketID, userID int64, found bool, err error) {
	local, domain, _ := strings.Cut(strings.ToLower(inbound), "@")

	for _, recipient := range recipients {
		rLocal, rDomain, ok := strings.Cut(strings.ToLower(strings.TrimSpace(recipient)), "@")
		if !ok || rDomain != domain {
			continue
		}
		tag, ok := strings.CutPrefix(rLocal, local+"+")
		if !ok {
			continue
		}
		parts := tokenPattern.FindStringSubmatch(tag)
		if parts == nil {
			continue
		}

		ticket, _ := strconv.ParseInt(parts[1], 10, 64)
		user, _ := strconv.ParseInt(parts[2], 10, 64)
		want, err := tokenSignature(ctx, ticket, user)
		if err != nil {
			return 0, 0, false, err
		}
		if hmac.Equal([]byte(want), []byte(parts[3])) {
			return ticket, user, true, nil
		}
	}

	return 0, 0, false, nil
}
