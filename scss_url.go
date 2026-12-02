package estilo

import (
	"strconv"
	"strings"
	"unicode"
)

const (
	dataScheme       = "data"
	base64Parameter  = "base64"
	base64Quantum    = 4
	maxBase64Padding = 2
	maxIPv4Octet     = 255
	ipv4Octets       = 4
	ipv6Parts        = 8
	ipv6PartDigits   = 4
	ipv4Parts        = 2
	hexBits          = 4
	hexLetterValue   = 10
)

func isValidURL(url string) bool {
	if len(url) > len(dataScheme) && strings.EqualFold(url[:len(dataScheme)], dataScheme) &&
		url[len(dataScheme)] == ':' {
		return isValidDataURL(url[len(dataScheme+":"):])
	}

	rest := url
	if end := strings.IndexAny(url, `:/\?#`); end >= 0 && url[end] == ':' {
		if !isValidScheme(url[:end]) {
			return false
		}

		rest = url[end+1:]
	}

	if len(rest) < len("//") || !isSlash(rest[0]) || !isSlash(rest[1]) {
		return true
	}

	return isValidAuthority(rest[len("//"):])
}

func isSlash(char byte) bool {
	return char == '/' || char == '\\'
}

func isValidScheme(scheme string) bool {
	if scheme == "" || !isLetter(scheme[0]) {
		return false
	}

	for index := range len(scheme) {
		char := scheme[index]
		if !isLetter(char) && !isDigit(char) && char != '+' && char != '-' && char != '.' {
			return false
		}
	}

	return true
}

type authority struct {
	hostStart int
	portStart int
	end       int
}

func isValidAuthority(text string) bool {
	found, ok := scanAuthority(text)
	if !ok {
		return false
	}

	hostEnd, port := found.end, ""
	if found.portStart >= 0 {
		hostEnd, port = found.portStart, text[found.portStart+1:found.end]
	}

	return !strings.ContainsAny(text[:max(found.hostStart-1, 0)], "@[]") &&
		isValidHost(text[found.hostStart:hostEnd]) && (port == "" || isDartInteger(port))
}

func scanAuthority(text string) (authority, bool) {
	found := authority{portStart: -1, end: len(text)}

	for index := 0; index < found.end; index++ {
		switch text[index] {
		case '[':
			if index != found.hostStart {
				continue
			}

			closing := strings.IndexByte(text[index:], ']')
			if closing < 0 {
				return found, false
			}

			index += closing
		case '@':
			found.hostStart, found.portStart = index+1, -1
		case ':':
			if found.portStart < 0 {
				found.portStart = index
			}
		case '/', '\\', '?', '#':
			found.end = index
		default:
		}
	}

	return found, true
}

func isValidHost(host string) bool {
	if host == "" || host[0] != '[' {
		return !strings.ContainsAny(host, "[]")
	}

	if host[len(host)-1] != ']' {
		return false
	}

	inner := host[len("[") : len(host)-len("]")]
	if strings.HasPrefix(inner, "v") {
		return isIPvFuture(inner[len("v"):])
	}

	address, zone, zoned := strings.Cut(inner, "%")

	return (!zoned || isValidZone(strings.TrimPrefix(zone, "25"))) && isIPv6(address)
}

func isValidUNCHost(path string) bool {
	root := path
	if server := strings.IndexByte(path[len(`\\`):], '\\'); server >= 0 {
		shareStart := len(`\\`) + server + 1
		if share := strings.IndexByte(path[shareStart:], '\\'); share >= 0 {
			root = path[:shareStart+share]
		}
	}

	host, _, _ := strings.Cut(strings.TrimLeft(root, `\`), `\`)

	switch {
	case host == "":
		return false
	case host[0] == '[':
		return isValidHost(host)
	case strings.Contains(host, ":"):
		return host[0] != 'v' && isValidHost("["+host+"]")
	default:
		return !strings.ContainsAny(host, "/?#[]@")
	}
}

func isValidZone(zone string) bool {
	for index := strings.IndexByte(zone, '%'); index >= 0; index = strings.IndexByte(zone, '%') {
		if index+len("%00") > len(zone) || !isHexDigit(zone[index+1]) ||
			!isHexDigit(zone[index+2]) {
			return false
		}

		zone = zone[index+len("%00"):]
	}

	return true
}

func isIPvFuture(text string) bool {
	version, address, found := strings.Cut(text, ".")
	if !found || version == "" || address == "" {
		return false
	}

	for index := range len(version) {
		if !isHexDigit(version[index]) {
			return false
		}
	}

	for index := range len(address) {
		char := address[index]
		if !isLetter(char) && !isDigit(char) &&
			strings.IndexByte("-._~!$&'()*+,;=:", char) < 0 {
			return false
		}
	}

	return true
}

func isIPv6(address string) bool {
	head, tail, wildcard := strings.Cut(address, "::")
	if !wildcard {
		parts, ok := ipv6PartCount(head)

		return ok && parts == ipv6Parts
	}

	if strings.Contains(head, ".") {
		return false
	}

	headParts, headOK := ipv6PartCount(head)
	tailParts, tailOK := ipv6PartCount(tail)

	return headOK && tailOK && headParts+tailParts < ipv6Parts
}

func ipv6PartCount(text string) (int, bool) {
	if text == "" {
		return 0, true
	}

	parts := strings.Split(text, ":")
	last := parts[len(parts)-1]

	if strings.Contains(last, ".") {
		return len(parts) - 1 + ipv4Parts, areHexParts(parts[:len(parts)-1]) && isIPv4(last)
	}

	return len(parts), areHexParts(parts)
}

func areHexParts(parts []string) bool {
	for _, part := range parts {
		if part == "" || len(part) > ipv6PartDigits {
			return false
		}

		for index := range len(part) {
			if !isHexDigit(part[index]) {
				return false
			}
		}
	}

	return true
}

func isIPv4(address string) bool {
	octets := strings.Split(address, ".")
	if len(octets) != ipv4Octets {
		return false
	}

	for _, octet := range octets {
		value, err := strconv.Atoi(octet)
		if err != nil || value < 0 || value > maxIPv4Octet || strconv.Itoa(value) != octet {
			return false
		}
	}

	return true
}

func isDartInteger(text string) bool {
	text = strings.TrimFunc(text, func(char rune) bool {
		return unicode.IsSpace(char) || char == '\uFEFF'
	})
	if text != "" && (text[0] == '+' || text[0] == '-') {
		text = text[1:]
	}

	isDigitOf := isDigit[byte]
	if len(text) > len("0x") && text[0] == '0' && text[1]|asciiCaseBit == 'x' {
		text, isDigitOf = text[len("0x"):], isHexDigit
	}

	for index := range len(text) {
		if !isDigitOf(text[index]) {
			return false
		}
	}

	return text != ""
}

func isValidDataURL(text string) bool {
	header, data, found := strings.Cut(text, ",")
	if !found || strings.ContainsAny(header, "#[]") {
		return false
	}

	mediaType, parameters, hasParameters := strings.Cut(header, ";")
	if mediaType != "" && strings.Count(mediaType, "/") != 1 {
		return false
	}

	for hasParameters {
		var parameter string

		parameter, parameters, hasParameters = strings.Cut(parameters, ";")
		if !strings.Contains(parameter, "=") {
			return !hasParameters && parameter == base64Parameter && isValidBase64(data)
		}
	}

	return true
}

func isValidBase64(data string) bool {
	units, firstPadding, padding := 0, -1, 0

	for index := 0; index < len(data); units++ {
		char, size := base64Unit(data[index:])
		index += size

		switch {
		case char == '=':
			if firstPadding < 0 {
				firstPadding = units
			}

			padding++
		case !isBase64Char(char):
			return false
		default:
		}
	}

	if firstPadding < 0 {
		return units%base64Quantum != 1
	}

	return units%base64Quantum == 0 && firstPadding+padding == units && padding <= maxBase64Padding
}

func isBase64Char(char byte) bool {
	return isLetter(char) || isDigit(char) || strings.IndexByte("+-/_", char) >= 0
}

func base64Unit(text string) (byte, int) {
	if text[0] != '%' {
		return text[0], 1
	}

	if len(text) < len("%00") || !isHexDigit(text[1]) || !isHexDigit(text[2]) {
		return 0, len("%00")
	}

	return hexDigitValue(text[1])<<hexBits | hexDigitValue(text[2]), len("%00")
}

func hexDigitValue(char byte) byte {
	if isDigit(char) {
		return char - '0'
	}

	return char | asciiCaseBit - 'a' + hexLetterValue
}
