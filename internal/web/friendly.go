package web

import "strings"

// friendlyError turns a connection failure into one sentence that says what to
// do next. The technical text stays in last_error for whoever wants it.
func friendlyError(host, mode, errText string) string {
	if mode == "mock" {
		return ""
	}
	if errText == "" {
		return ""
	}
	if host == "" {
		return "لسه ما اخترناش راوتر — اضغط «دوّر على الراوتر»."
	}
	low := strings.ToLower(errText)
	switch {
	case strings.Contains(errText, "لا يوجد إعداد للتحقق"):
		return "لسه ما اعتمدناش بصمة الراوتر ده — اضغط «اتصل» جنب العنوان وهنسجّلها أول مرة."
	case strings.Contains(errText, "شهادة"):
		return "الراوتر مش مجهّز للاتصال الآمن (مفيش شهادة على 8729) — افتح «متقدم» وشوف خطوات تجهيز الراوتر."
	case strings.Contains(low, "refused"), strings.Contains(low, "بورت"):
		return "الراوتر رافض الاتصال على البورت 8729 — اتأكد إن api-ssl شغال عليه."
	case strings.Contains(low, "timeout"), strings.Contains(low, "no route"), strings.Contains(low, "unreachable"):
		return "الراوتر مش بيرد — اتأكد إن اللابتوب على نفس شبكة الراوتر."
	case strings.Contains(low, "cannot log in"), strings.Contains(low, "login"), strings.Contains(low, "password"), strings.Contains(low, "auth"):
		return "اليوزر أو الباسورد مش مظبوط — اكتبهم تاني."
	case strings.Contains(low, "certificate"), strings.Contains(low, "x509"), strings.Contains(low, "tls"):
		return "شهادة الراوتر مش مطابقة — اضغط «دوّر على الراوتر» تاني واعتمد البصمة الجديدة."
	}
	return "الاتصال ما نجحش — جرّب «دوّر على الراوتر» تاني، ولو فضل كده افتح «متقدم» وشوف التفاصيل."
}
