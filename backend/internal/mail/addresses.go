package mail

import (
	"mime"
	"strings"
	"unicode"
	"unicode/utf8"

	message "github.com/emersion/go-message"
	mimeMail "github.com/emersion/go-message/mail"
)

// Address.String produces RFC 2047 wire headers. Local API metadata instead
// needs readable UTF-8, with quoted names so commas and quotes still round-trip.
func displayAddress(address *mimeMail.Address) string {
	if address.Name == "" {
		return address.String()
	}
	name := address.Name
	// Address parsing leaves encoded words inside quoted names untouched. Decode
	// the name after parsing, so decoded punctuation cannot change the mailbox.
	decoder := mime.WordDecoder{CharsetReader: message.CharsetReader}
	if decoded, err := decoder.DecodeHeader(name); err == nil && utf8.ValidString(decoded) {
		name = decoded
	}
	// Go string escapes (for example \u00a0) are not RFC quoted pairs. Preserve
	// Unicode spacing and escape only the quote/backslash delimiters.
	name = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, name)
	name = strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(name)
	return `"` + name + `" <` + address.Address + ">"
}

// Decode older imported metadata at the read boundary, without reimporting mail
// or changing message identities, snapshots, or personal reading state.
func readableAddresses(value string) string {
	if !strings.Contains(value, "=?") {
		return value
	}
	addresses, err := mimeMail.ParseAddressList(value)
	if err != nil {
		return value
	}
	result := make([]string, len(addresses))
	for i, address := range addresses {
		result[i] = displayAddress(address)
	}
	return strings.Join(result, ", ")
}

func readableAddress(value *string) *string {
	if value == nil {
		return nil
	}
	result := readableAddresses(*value)
	return &result
}

func (envelope *Envelope) readableAddresses() {
	envelope.From = readableAddress(envelope.From)
	for _, addresses := range [][]string{envelope.To, envelope.CC, envelope.BCC, envelope.ReplyTo} {
		for i, address := range addresses {
			addresses[i] = readableAddresses(address)
		}
	}
}
