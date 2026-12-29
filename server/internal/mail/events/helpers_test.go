package events_test

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
)

func s(text string) *string { return &text }

func b64(b []byte) string { return base64.StdEncoding.EncodeToString(b) }

func hmacHex(key []byte, message string) string {
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(message))
	return hex.EncodeToString(mac.Sum(nil))
}

const (
	inNow = 1_793_000_000
	inMax = 1024 * 1024
	inRaw = "Received-SPF: pass (provider) envelope-from=\"ann@sender.example\";\r\n" +
		"Received: from mx.sender.example by mx.provider.example;\r\n" +
		"From: Ann <ann@sender.example>\r\nTo: team@banyan.example\r\nSubject: Hi\r\n\r\nHello\r\n"
)

const snsCertURL = "https://sns.us-east-1.amazonaws.com/SimpleNotificationService-abc.pem"

const evNow = 1_793_091_200

const postmarkBounce = `{
  "RecordType": "Bounce",
  "MessageStream": "outbound",
  "ID": 4323372036854775807,
  "Type": "HardBounce",
  "TypeCode": 1,
  "Name": "Hard bounce",
  "Tag": "Test",
  "MessageID": "883953f4-6105-42a2-a16a-77a8eac79483",
  "Metadata": {"banyan": "0190d0c4-7e9a-7b3c-9f12-1a2b3c4d5e6f"},
  "ServerID": 23,
  "Description": "The server was unable to deliver your message (ex: unknown user, mailbox not found).",
  "Details": "Test bounce details",
  "Email": "john@example.com",
  "From": "sender@example.com",
  "BouncedAt": "2019-11-05T16:33:54.9070259Z",
  "DumpAvailable": true,
  "Inactive": true,
  "CanActivate": true,
  "Subject": "Test subject",
  "Content": "Test content"
}`
