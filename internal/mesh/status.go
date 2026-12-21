package mesh

import "strings"

// Only local codes may reach disk. Never serialize an underlying error,
// request, certificate or server-provided message.
type reason string

func (r reason) Error() string { return string(r) }

// The active session owns the latest transition. A concurrent re-enrollment
// passes nil to leave the connection status intact until the handoff.
type Status struct{ last string }

func (s *Status) Set(value string) {
	if s != nil && s.last != value && privateFile("status.txt", []byte(value+"\n")) == nil {
		s.last = value
	}
}
func (s *Status) Fail(err error) {
	if s == nil {
		return
	}
	code, ok := err.(reason)
	if !ok {
		code = "invalid_response"
	}
	s.Set("failed " + s.last + " " + string(code))
}

func (s *Status) Discovery(err error) {
	if err == nil {
		if !strings.HasPrefix(s.last, "discovering") {
			s.Set("discovering")
		}
		return
	}
	code, ok := err.(reason)
	if !ok {
		code = "invalid_advert"
	}
	s.Set("discovering " + string(code))
}
