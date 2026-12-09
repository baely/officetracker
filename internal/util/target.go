package util

import "github.com/baely/officetracker/pkg/model"

// ClampTargetPercent normalises an attendance target percentage to the valid
// 0-100 range, where 0 means no target is set.
func ClampTargetPercent(percent int) int {
	if percent < 0 {
		return 0
	}
	if percent > 100 {
		return 100
	}
	return percent
}

// NormaliseTargetCadence maps any stored or submitted cadence onto a known
// value, falling back to monthly (the only cadence before weekly was added).
func NormaliseTargetCadence(cadence string) string {
	if cadence == model.TargetCadenceWeekly {
		return model.TargetCadenceWeekly
	}
	return model.TargetCadenceMonthly
}
