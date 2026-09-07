package datetime_test

import (
	"testing"
	"time"

	"github.com/pivotkernel/gothend/pkg/datetime"
)

func TestFromTime(t *testing.T) {
	knownTime := time.Date(2024, 6, 14, 12, 34, 56, 789000000, time.UTC)
	expectedMinute := knownTime.Minute()

	// Execution: Convert the known time to a datetime object.
	actualDatetime := datetime.Must(datetime.Time(knownTime))

	// Assertions: Check if the conversion was successful and the minute matches.
	if actualDatetime.ToTime().IsZero() {
		t.Fatalf("Expected non-zero datetime, got zero: %v", actualDatetime)
	}

	if expectedMinute != actualDatetime.ToTime().Minute() {
		t.Errorf("Expected minute %d, got %d", expectedMinute, actualDatetime.ToTime().Minute())
	}
}

func TestFromDate(t *testing.T) {
	mockDate := time.Date(2024, 6, 14, 0, 0, 0, 0, datetime.GetLocalTimeLocation())

	mockDateString := mockDate.Format(datetime.DateTimeFormat)

	testDateString := datetime.MustFromDateStr("2024-06-14 00:00:00").ToTime().UTC().Format(datetime.DateTimeFormat)

	if mockDateString != testDateString {
		t.Errorf("Expected date %s, got %s", mockDate, testDateString)
	}
}
