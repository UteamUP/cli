package cmd

import (
	"regexp"
	"strings"
	"unicode"

	"github.com/uteamup/cli/internal/security"
)

var publicGUIDPattern = regexp.MustCompile("^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$")

func validPublicGUID(guid string) bool {
	return publicGUIDPattern.MatchString(guid) && guid != "00000000-0000-0000-0000-000000000000"
}

func plainTableText(value string) string {
	return security.SafeText(strings.Map(func(c rune) rune {
		if unicode.In(c, unicode.Cf) {
			return -1
		}
		return c
	}, value))
}
