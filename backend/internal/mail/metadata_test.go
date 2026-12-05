package mail

import (
	"testing"
	"time"
)

func TestMIMEEncodedSubjectBodyAndFilenames(t *testing.T) {
	for _, disposition := range []string{
		`attachment; filename="=?UTF-8?Q?relat=C3=B3rio.pdf?="`,
		`attachment; filename="=?UTF-8?B?cmVsYXTDs3Jpby5wZGY=?="`,
		`attachment; filename*=utf-8''relat%C3%B3rio.pdf`,
		`attachment; filename*0*=utf-8''relat%C3; filename*1*=%B3rio.pdf`,
	} {
		t.Run(disposition, func(t *testing.T) {
			raw := "From: Support <support@example.test>\r\nTo: reader@example.test\r\n" +
				"Subject: =?UTF-8?Q?Ol=C3=A1?=\r\n\t=?UTF-8?B?IG11bmRv?=\r\n" +
				"Content-Type: multipart/mixed; boundary=b\r\n\r\n" +
				"--b\r\nContent-Type: text/plain; charset=iso-8859-1\r\nContent-Transfer-Encoding: quoted-printable\r\n\r\nOl=E1\r\n" +
				"--b\r\nContent-Type: application/pdf\r\nContent-Disposition: " + disposition + "\r\n\r\nfixture\r\n--b--\r\n"
			_, m, err := ParseMIME([]byte(raw), time.Now(), "inbox")
			must(t, err)
			if *m.Subject != "Olá mundo" || *m.Text != "Olá" || len(m.Attachments) != 1 || *m.Attachments[0].Filename != "relatório.pdf" {
				t.Fatalf("encoded metadata did not round-trip: %+v", m)
			}
		})
	}
}
