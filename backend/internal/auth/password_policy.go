package auth

import "strings"

// MinPasswordLength and MaxPasswordLength bound accepted passwords. The
// maximum also bounds the input passed to scrypt.
const (
	MinPasswordLength = 8
	MaxPasswordLength = 1024
)

// commonPasswords lists frequently breached passwords that satisfy the
// length rule. It is deliberately small and offline: the backend never sends
// password material (or hashes of it) to an external breach service.
var commonPasswords = func() map[string]bool {
	list := []string{
		"password", "password1", "password12", "password123", "password1234", "passw0rd", "p@ssw0rd", "p@ssword",
		"12345678", "123456789", "1234567890", "0123456789", "87654321", "11111111", "00000000", "12341234",
		"123123123", "11223344", "123qweasd", "1q2w3e4r", "1q2w3e4r5t", "1qaz2wsx", "1qazxsw2", "zaq12wsx",
		"qwertyui", "qwerty12", "qwerty123", "qwertyuiop", "asdfghjk", "asdfghjkl", "zxcvbnm1", "abcd1234",
		"abc12345", "abcdefgh", "iloveyou", "iloveyou1", "sunshine", "princess", "football", "baseball",
		"superman", "starwars", "trustno1", "letmein1", "welcome1", "welcome123", "whatever", "computer",
		"internet", "michelle", "jennifer", "corvette", "mercedes", "dragon123", "monkey123", "master123",
		"changeme", "changeme1", "default1", "administrator", "admin123", "admin1234", "secret123", "test1234",
		"testtest", "qazwsxedc", "q1w2e3r4", "aa123456", "a1234567", "1234qwer", "qwer1234", "lovelove",
		"divevault", "divevault1", "divevault123", "scubadiver", "scubadiving", "diving123",
	}
	set := make(map[string]bool, len(list))
	for _, value := range list {
		set[value] = true
	}
	return set
}()

// PasswordProblem returns a user-facing reason why password is not
// acceptable, or "" when it is. email may be empty.
func PasswordProblem(password string, email string) string {
	if len(password) < MinPasswordLength {
		return "Password must be at least 8 characters"
	}
	if len(password) > MaxPasswordLength {
		return "Password must be at most 1024 characters"
	}
	normalized := strings.ToLower(strings.TrimSpace(password))
	if commonPasswords[normalized] {
		return "Password is too common; choose a less predictable one"
	}
	email = strings.ToLower(strings.TrimSpace(email))
	if email != "" {
		local, _, _ := strings.Cut(email, "@")
		if normalized == email || (len(local) >= 4 && normalized == local) {
			return "Password must not be the same as the email address"
		}
	}
	return ""
}
