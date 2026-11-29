package mailer

import (
	"fmt"
	"html"
	"regexp"
	"strings"
	"time"
)

// Brand is what every e-mail shows: the client's logo and name, "by" the CRM product.
type Brand struct {
	AppName string // קהילה+
	OrgName string // מינהל קהילתי מעלה רמות
	LogoURL string // absolute https URL of the client's logo; no image when empty
	Color   string // client's brand color (#rrggbb), the default teal otherwise
}

// Action is the main button of an e-mail.
type Action struct {
	Label string
	URL   string
}

const defaultColor = "#0f766e"

var (
	hexColor  = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)
	urlInText = regexp.MustCompile(`https?://[^\s<>"']+`)
)

func (b Brand) color() string {
	if hexColor.MatchString(b.Color) {
		return b.Color
	}
	return defaultColor
}

func safeURL(u string) bool {
	return strings.HasPrefix(u, "https://") || strings.HasPrefix(u, "http://")
}

func (b Brand) title() string {
	if b.OrgName == "" {
		return b.AppName
	}
	return b.OrgName + " · " + b.AppName
}

// Invitation asks a new user to choose a password.
func Invitation(b Brand, to, fullName, username, link string, valid time.Duration) Mail {
	subject := "הזמנה למערכת " + b.AppName + " – " + orDefault(b.OrgName, b.AppName)
	lines := []string{
		"שלום " + fullName + ",",
		"נפתח עבורך חשבון במערכת " + b.AppName + " של " + orDefault(b.OrgName, "הארגון") + ".",
		"שם המשתמש שלך: " + username,
		"כדי להפעיל את החשבון, בחרו סיסמה בקישור הבא. לאחר מכן יישלח אליכם קוד אימות בן 6 ספרות לכתובת זו.",
	}
	return build(b, to, subject, lines, "בחירת סיסמה והפעלת החשבון", link,
		"הקישור אישי ובתוקף "+Duration(valid)+". אם לא ציפיתם להזמנה זו, אפשר להתעלם מהאימייל.")
}

// Code carries the 6-digit verification code.
func Code(b Brand, to, fullName, code string, valid time.Duration) Mail {
	subject := "קוד האימות שלך: " + code + " – " + b.AppName
	text := strings.Join([]string{
		"שלום " + fullName + ",",
		"",
		"קוד האימות לכניסה ל" + b.AppName + ":",
		"",
		"    " + code,
		"",
		"הקוד בתוקף " + Duration(valid) + " ולשימוש חד־פעמי. אל תמסרו אותו לאף אחד – צוות המערכת לעולם לא יבקש אותו.",
		"אם לא ניסיתם להתחבר, מומלץ להחליף סיסמה.",
		"",
		"— " + b.title(),
	}, "\n")
	body := p("שלום "+fullName+",") +
		p("קוד האימות לכניסה ל"+b.AppName+":") +
		`<p style="margin:20px 0;text-align:center"><span dir="ltr" style="display:inline-block;font-size:34px;font-weight:700;letter-spacing:10px;padding:12px 18px;background:#f1f5f9;border-radius:12px;color:#0f172a;font-family:Consolas,Menlo,monospace">` +
		html.EscapeString(code) + `</span></p>` +
		small("הקוד בתוקף "+Duration(valid)+" ולשימוש חד־פעמי. אל תמסרו אותו לאף אחד – צוות המערכת לעולם לא יבקש אותו. אם לא ניסיתם להתחבר, מומלץ להחליף סיסמה.")
	return Mail{To: to, Subject: subject, Text: text, HTML: layout(b, body)}
}

// PasswordReset links to the "choose a new password" page.
func PasswordReset(b Brand, to, fullName, link string, valid time.Duration) Mail {
	lines := []string{
		"שלום " + fullName + ",",
		"התקבלה בקשה לאיפוס הסיסמה שלך במערכת " + b.AppName + ".",
		"לבחירת סיסמה חדשה לחצו על הקישור. לאחר השינוי כל החיבורים הקיימים ינותקו, והכניסה הבאה תדרוש קוד אימות שיישלח לאימייל.",
	}
	return build(b, to, "איפוס סיסמה – "+b.AppName, lines, "בחירת סיסמה חדשה", link,
		"הקישור אישי, חד־פעמי ובתוקף "+Duration(valid)+". אם לא ביקשתם איפוס – התעלמו מהאימייל, הסיסמה לא תשתנה.")
}

// Notice wraps a plain notification (reminder, contract link…) in the same
// layout, with an optional main button. Links left in the text are clickable.
func Notice(b Brand, to, subject, body string, action *Action) Mail {
	var out strings.Builder
	for _, para := range strings.Split(body, "\n") {
		out.WriteString(pLinked(para))
	}
	text := body
	if action != nil && safeURL(action.URL) {
		out.WriteString(button(b, action.Label, action.URL))
		text += "\n\n" + action.Label + ":\n" + action.URL
	}
	return Mail{To: to, Subject: subject, Text: text + "\n\n— " + b.title(), HTML: layout(b, out.String())}
}

func build(b Brand, to, subject string, lines []string, action, link, note string) Mail {
	text := strings.Join(lines, "\n\n") + "\n\n" + action + ":\n" + link + "\n\n" + note + "\n\n— " + b.title()
	var body strings.Builder
	for _, l := range lines {
		body.WriteString(p(l))
	}
	body.WriteString(button(b, action, link))
	body.WriteString(small(note))
	return Mail{To: to, Subject: subject, Text: text, HTML: layout(b, body.String())}
}

// button is a bulletproof CTA (a padded link inside a table cell, so Outlook
// keeps the colour) followed by the same link written out for copy-paste.
func button(b Brand, label, link string) string {
	href := html.EscapeString(link)
	return `<table role="presentation" cellpadding="0" cellspacing="0" align="center" style="margin:24px auto 8px"><tr>` +
		`<td align="center" style="border-radius:12px;background:` + b.color() + `">` +
		`<a href="` + href + `" target="_blank" style="display:inline-block;padding:14px 32px;font-family:Arial,Helvetica,sans-serif;font-size:16px;font-weight:700;color:#ffffff;text-decoration:none;border-radius:12px">` +
		html.EscapeString(label) + `</a></td></tr></table>` +
		`<p style="margin:16px 0 4px;font-size:12px;color:#64748b;text-align:center">אם הכפתור לא נפתח, אפשר להשתמש בקישור:</p>` +
		`<p dir="ltr" style="margin:0 0 20px;font-size:12px;text-align:center;word-break:break-all"><a href="` + href + `" target="_blank" style="color:` + b.color() + `">` + href + `</a></p>`
}

func layout(b Brand, inner string) string {
	const font = "font-family:Arial,Helvetica,sans-serif;"
	org := orDefault(b.OrgName, b.AppName)
	logo := ""
	if safeURL(b.LogoURL) {
		logo = `<td width="72" style="padding-left:14px;vertical-align:middle"><img src="` + html.EscapeString(b.LogoURL) + `" alt="` + html.EscapeString(org) +
			`" height="64" style="display:block;height:64px;width:auto;max-width:72px;border:0"></td>`
	}
	return `<!doctype html><html lang="he" dir="rtl"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">` +
		`<meta name="color-scheme" content="light"></head>` +
		`<body style="margin:0;padding:0;background:#f1f5f9">` +
		`<table role="presentation" width="100%" cellpadding="0" cellspacing="0" style="background:#f1f5f9"><tr><td align="center" style="padding:24px 12px">` +
		`<table role="presentation" width="100%" cellpadding="0" cellspacing="0" style="max-width:560px;background:#ffffff;border-radius:16px;overflow:hidden;border:1px solid #e2e8f0">` +
		`<tr><td style="height:6px;line-height:6px;font-size:0;background:` + b.color() + `">&nbsp;</td></tr>` +
		`<tr><td dir="rtl" style="padding:20px 24px 16px;border-bottom:1px solid #e2e8f0">` +
		`<table role="presentation" cellpadding="0" cellspacing="0"><tr>` + logo +
		`<td style="vertical-align:middle;` + font + `text-align:right"><div style="font-size:18px;font-weight:700;color:#0f172a">` + html.EscapeString(org) + `</div></td>` +
		`</tr></table></td></tr>` +
		`<tr><td dir="rtl" style="padding:24px;` + font + `font-size:15px;line-height:1.7;color:#1e293b;text-align:right">` + inner + `</td></tr>` +
		`<tr><td dir="rtl" style="padding:14px 24px;background:#f8fafc;border-top:1px solid #e2e8f0;` + font + `font-size:12px;color:#94a3b8;text-align:center">` +
		`מופעל על ידי <b style="color:#64748b">` + html.EscapeString(b.AppName) + `</b></td></tr>` +
		`</table></td></tr></table></body></html>`
}

// pLinked is p() with the URLs of the text turned into links.
func pLinked(s string) string {
	if s == "" {
		return ""
	}
	var out strings.Builder
	last := 0
	for _, m := range urlInText.FindAllStringIndex(s, -1) {
		out.WriteString(html.EscapeString(s[last:m[0]]))
		u := html.EscapeString(s[m[0]:m[1]])
		out.WriteString(`<a href="` + u + `" target="_blank" dir="ltr" style="color:#0f766e;word-break:break-all">` + u + `</a>`)
		last = m[1]
	}
	out.WriteString(html.EscapeString(s[last:]))
	return `<p style="margin:0 0 12px">` + out.String() + `</p>`
}

func p(s string) string {
	if s == "" {
		return ""
	}
	return `<p style="margin:0 0 12px">` + html.EscapeString(s) + `</p>`
}

func small(s string) string {
	return `<p style="margin:0 0 8px;font-size:13px;color:#64748b">` + html.EscapeString(s) + `</p>`
}

func orDefault(s, def string) string {
	if strings.TrimSpace(s) == "" {
		return def
	}
	return s
}

// Duration writes a validity period in Hebrew ("24 שעות", "10 דקות").
func Duration(d time.Duration) string {
	switch {
	case d >= 48*time.Hour && d%(24*time.Hour) == 0:
		return fmt.Sprintf("%d ימים", int(d/(24*time.Hour)))
	case d == 24*time.Hour:
		return "24 שעות"
	case d == time.Hour:
		return "שעה אחת"
	case d >= 2*time.Hour && d%time.Hour == 0:
		return fmt.Sprintf("%d שעות", int(d/time.Hour))
	case d == time.Minute:
		return "דקה אחת"
	default:
		return fmt.Sprintf("%d דקות", int(d.Round(time.Minute)/time.Minute))
	}
}
