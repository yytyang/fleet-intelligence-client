// SPDX-FileCopyrightText: Copyright (c) 2026, NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package cmdutil

import (
	"slices"
	"strings"
	"testing"
)

func TestParseCommaListTrimsUnicodeWhitespace(t *testing.T) {
	got, err := ParseCommaList("\u00a0node-a\t,\u2003node-b\n")
	if err != nil || !slices.Equal(got, []string{"node-a", "node-b"}) {
		t.Fatalf("ParseCommaList got %q, %v", got, err)
	}
}

func TestParseCommaListPreservesRepeatedValues(t *testing.T) {
	got, err := ParseCommaList("node-b,node-a,node-b")
	if err != nil || !slices.Equal(got, []string{"node-b", "node-a", "node-b"}) {
		t.Fatalf("ParseCommaList got %q, %v", got, err)
	}
}

func TestParseCommaListRejectsWhitespaceOnlyMember(t *testing.T) {
	got, err := ParseCommaList("node-a,\u2003,node-b")
	if got != nil || err == nil || !strings.Contains(err.Error(), "empty values") {
		t.Fatalf("ParseCommaList got %q, %v", got, err)
	}
}

func TestParseTypedListPreservesValuesForSDKValidation(t *testing.T) {
	type eventKind string
	got, err := ParseTypedList[eventKind]("event-type", " Custom, info ")
	if err != nil || !slices.Equal(got, []eventKind{"Custom", "info"}) {
		t.Fatalf("ParseTypedList got %q, %v", got, err)
	}
}

func TestParseTypedListNamesFlagInListError(t *testing.T) {
	type eventKind string
	got, err := ParseTypedList[eventKind]("event-type", "warning,")
	if got != nil || err == nil || !strings.Contains(err.Error(), "invalid event-type") {
		t.Fatalf("ParseTypedList got %q, %v", got, err)
	}
}

func TestParseIntListRejectsNegativeMember(t *testing.T) {
	got, err := ParseIntList("gpu-count", "8,-1")
	if got != nil || err == nil || !strings.Contains(err.Error(), `gpu-count "-1": expected a non-negative integer`) {
		t.Fatalf("ParseIntList got %v, %v", got, err)
	}
}

func TestParseIntListRejectsOverflow(t *testing.T) {
	got, err := ParseIntList("gpu-count", "18446744073709551616")
	if got != nil || err == nil || !strings.Contains(err.Error(), "expected an integer") {
		t.Fatalf("ParseIntList got %v, %v", got, err)
	}
}

func TestParseIntListRejectsFractionalMember(t *testing.T) {
	got, err := ParseIntList("gpu-count", "8,2.5")
	if got != nil || err == nil || !strings.Contains(err.Error(), `gpu-count "2.5": expected an integer`) {
		t.Fatalf("ParseIntList got %v, %v", got, err)
	}
}

func TestValidateRFC3339FlagAcceptsOffsetAndFraction(t *testing.T) {
	if err := ValidateRFC3339Flag("start", "2026-06-15T12:34:56.789+05:30"); err != nil {
		t.Fatalf("ValidateRFC3339Flag rejected a valid timestamp: %v", err)
	}
}

func TestValidateRFC3339FlagRejectsInvalidLeapDay(t *testing.T) {
	err := ValidateRFC3339Flag("end", "2026-02-29T12:00:00Z")
	if err == nil || !strings.Contains(err.Error(), "end must be RFC3339") {
		t.Fatalf("ValidateRFC3339Flag got %v", err)
	}
}
