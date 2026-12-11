package ops

import (
	"errors"
	"math"
	"regexp"
	"time"
)

var (
	ErrInvalid = errors.New("invalid operations request")
	ErrMissing = errors.New("operations record not found")
	ErrLimit   = errors.New("alert rule limit reached")
	ruleName   = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9 _-]{0,59}$`)
)

type Config struct {
	Name      string  `json:"name"`
	Metric    string  `json:"metric"`
	Source    string  `json:"source"`
	Severity  string  `json:"severity"`
	Operator  string  `json:"operator"`
	Threshold float64 `json:"threshold"`
	Interval  int     `json:"intervalSeconds"`
	Sustain   int     `json:"sustainSeconds"`
	Cooldown  int     `json:"cooldownSeconds"`
	Enabled   bool    `json:"enabled"`
}

func (c Config) Valid() bool {
	if !ruleName.MatchString(c.Name) || (c.Severity != "warning" && c.Severity != "critical") ||
		(c.Operator != "above" && c.Operator != "below") || c.Interval < 5 || c.Interval > 300 ||
		c.Sustain < 0 || c.Sustain > 3600 || c.Cooldown < 0 || c.Cooldown > 86400 ||
		math.IsNaN(c.Threshold) || math.IsInf(c.Threshold, 0) || c.Threshold < 0 {
		return false
	}
	switch c.Metric {
	case "postgres", "redis", "kafka", "collector":
		return c.Source == "system" && c.Operator == "below" && c.Threshold == 1
	case "error_rate", "latency", "throughput":
		if c.Source != "local" && c.Source != "generated" {
			return false
		}
		if c.Metric == "error_rate" {
			return c.Threshold <= 100
		}
		return c.Threshold <= 1e6
	default:
		return false
	}
}

type Rule struct {
	ID int64 `json:"id"`
	Config
	LastEvaluation *time.Time `json:"lastEvaluation"`
	PendingSince   *time.Time `json:"pendingSince"`
	CooldownUntil  *time.Time `json:"cooldownUntil"`
}

type Alert struct {
	ID             int64      `json:"id"`
	RuleID         int64      `json:"ruleId"`
	Name           string     `json:"name"`
	Metric         string     `json:"metric"`
	Source         string     `json:"source"`
	Severity       string     `json:"severity"`
	Observed       float64    `json:"observed"`
	OpenedAt       time.Time  `json:"openedAt"`
	AcknowledgedAt *time.Time `json:"acknowledgedAt"`
	ResolvedAt     *time.Time `json:"resolvedAt"`
	Resolution     *string    `json:"resolution"`
}

type Event struct {
	ID       int64          `json:"id"`
	At       time.Time      `json:"at"`
	Severity string         `json:"severity"`
	Source   string         `json:"source"`
	Type     string         `json:"type"`
	Message  string         `json:"message"`
	Detail   map[string]any `json:"detail"`
}

type EventFilter struct {
	Severity, Source, Type, Search string
	Hours, Limit                   int
	Before                         int64
}

type EventPage struct {
	Events     []Event `json:"events"`
	NextBefore int64   `json:"nextBefore,omitempty"`
}

type decision struct {
	action   string
	pending  *time.Time
	cooldown *time.Time
}

func evaluate(rule Rule, open bool, value *float64, now time.Time) decision {
	result := decision{cooldown: rule.CooldownUntil}
	if value == nil {
		return result
	}
	breaching := (rule.Operator == "above" && *value > rule.Threshold) ||
		(rule.Operator == "below" && *value < rule.Threshold)
	if !breaching {
		if open {
			result.action = "resolved"
			until := now.Add(time.Duration(rule.Cooldown) * time.Second)
			result.cooldown = &until
		}
		return result
	}
	if open {
		return result
	}
	result.pending = rule.PendingSince
	// A long interruption cannot establish continuity across missed evaluations.
	if result.pending == nil || rule.LastEvaluation == nil || now.Sub(*rule.LastEvaluation) > time.Duration(rule.Interval+5)*time.Second {
		result.pending = &now
	}
	if now.Sub(*result.pending) >= time.Duration(rule.Sustain)*time.Second &&
		(rule.CooldownUntil == nil || !now.Before(*rule.CooldownUntil)) {
		result.action = "triggered"
		result.pending = nil
	}
	return result
}
