package analytics

import "github.com/darf/portal/internal/domain"

// platformArg / languageArg render nullable enums as an insert argument: nil for
// NULL, otherwise the text value (pgx encodes it into the enum column).
func platformArg(p *domain.Platform) any {
	if p == nil {
		return nil
	}
	return string(*p)
}

func languageArg(l *domain.Language) any {
	if l == nil {
		return nil
	}
	return string(*l)
}

func eventType(s string) domain.EventType { return domain.EventType(s) }
