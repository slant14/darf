package analytics

import "github.com/darf/portal/internal/domain"

func eventType(s string) domain.EventType { return domain.EventType(s) }
