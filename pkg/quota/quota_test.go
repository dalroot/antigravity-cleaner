package quota

import (
	"database/sql"
	"path/filepath"
	"strings"
	"testing"
	"time"

	_ "modernc.org/sqlite"
)

func TestExtractRefreshToken(t *testing.T) {
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "state.vscdb")

	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatalf("failed to create sqlite db: %v", err)
	}

	_, err = db.Exec("CREATE TABLE ItemTable (key TEXT PRIMARY KEY, value TEXT)")
	if err != nil {
		t.Fatalf("failed to create ItemTable: %v", err)
	}

	// Insert mock oauthToken
	fakeToken := "dummy_prefix_1//04test_mock_refresh_token_xyz123_suffix"
	_, err = db.Exec("INSERT INTO ItemTable (key, value) VALUES ('antigravityUnifiedStateSync.oauthToken', ?)", fakeToken)
	if err != nil {
		t.Fatalf("failed to insert token: %v", err)
	}
	db.Close()

	token, err := ExtractRefreshToken(dbPath)
	if err != nil {
		t.Fatalf("ExtractRefreshToken failed: %v", err)
	}

	if !strings.HasPrefix(token, "1//04test_mock_refresh_token") {
		t.Errorf("unexpected extracted token: %s", token)
	}
}

func TestRenderQuota(t *testing.T) {
	rem := 0.75
	groups := []QuotaGroup{
		{
			DisplayName: "Claude and GPT models",
			Buckets: []QuotaBucket{
				{
					Window:            "5h",
					RemainingFraction: &rem,
					ResetTime:         time.Now().Add(2 * time.Hour),
				},
			},
		},
	}
	detailed := []DetailedQuotaBucket{
		{
			ModelID:           "gemini-2.5-pro",
			RemainingFraction: &rem,
			ResetTime:         time.Now().Add(1 * time.Hour),
		},
		{
			ModelID:           "gemini-3.1-flash-image",
			RemainingFraction: &rem,
			ResetTime:         time.Now().Add(1 * time.Hour),
		},
	}

	output := RenderQuota(groups, detailed)
	if !strings.Contains(output, "Gemini Models") {
		t.Errorf("expected Gemini Models in output, got: %s", output)
	}
	if !strings.Contains(output, "Claude and GPT models") {
		t.Errorf("expected Claude and GPT models in output, got: %s", output)
	}
	if !strings.Contains(output, "Gemini Image Generation") || !strings.Contains(output, "gemini-3.1-flash-image") {
		t.Errorf("expected Gemini Image Generation in output, got: %s", output)
	}
	if !strings.Contains(output, "75%") {
		t.Errorf("expected 75%% in output, got: %s", output)
	}

	rawOutput := RenderQuotaRaw(groups, detailed)
	if !strings.Contains(rawOutput, "gemini-2.5-pro") {
		t.Errorf("expected gemini-2.5-pro in raw output, got: %s", rawOutput)
	}
}

func TestParseQuotaSummaryAndBankedResets(t *testing.T) {
	expire := time.Now().UTC().Add(48 * time.Hour).Truncate(time.Second)
	reset := time.Now().UTC().Add(3 * time.Hour).Truncate(time.Second)
	payload := `{
		"response": {
			"groups": [
				{
					"displayName": "Claude and GPT models",
					"buckets": [
						{
							"bucketId": "b1",
							"window": "5h",
							"remainingFraction": 0.4,
							"resetTime": "` + reset.Format(time.RFC3339) + `"
						}
					]
				}
			],
			"bankedResets": [
				{
					"resetId": "reset-1",
					"displayLabel": "Bonus Reset",
					"expireTime": "` + expire.Format(time.RFC3339) + `",
					"claimable": false,
					"ineligibleReason": "BANKED_QUOTA_RESET_INELIGIBLE_REASON_USAGE_BELOW_THRESHOLD",
					"remainingCount": 2,
					"bucketIds": ["b1"]
				},
				{
					"resetId": "reset-2",
					"displayLabel": "Team Reset",
					"claimable": true,
					"remainingCount": 1
				}
			]
		}
	}`

	groups, banked, err := ParseQuotaSummary([]byte(payload))
	if err != nil {
		t.Fatalf("ParseQuotaSummary failed: %v", err)
	}
	if len(groups) != 1 || len(groups[0].Buckets) != 1 {
		t.Fatalf("expected 1 group with 1 bucket, got %+v", groups)
	}
	if !groups[0].Buckets[0].ResetTime.Equal(reset) {
		t.Errorf("expected reset time %v, got %v", reset, groups[0].Buckets[0].ResetTime)
	}
	if len(banked) != 2 {
		t.Fatalf("expected 2 banked resets, got %d", len(banked))
	}
	if !banked[0].ExpireTime.Equal(expire) {
		t.Errorf("expected expire time %v, got %v", expire, banked[0].ExpireTime)
	}
	if banked[0].Claimable || banked[0].RemainingCount != 2 {
		t.Errorf("unexpected first banked reset: %+v", banked[0])
	}
	if !banked[1].Claimable || banked[1].ResetID != "reset-2" {
		t.Errorf("unexpected second banked reset: %+v", banked[1])
	}

	rendered := RenderQuotaWithBanked(groups, nil, banked)
	if !strings.Contains(rendered, "Banked Quota Resets") {
		t.Errorf("expected Banked Quota Resets section, got: %s", rendered)
	}
	if !strings.Contains(rendered, "Ineligible (usage below threshold)") {
		t.Errorf("expected formatted ineligible reason, got: %s", rendered)
	}
	if !strings.Contains(rendered, "Claimable") {
		t.Errorf("expected Claimable status, got: %s", rendered)
	}
}

func TestFormatBankedResetIneligibleReason(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"", ""},
		{"BANKED_QUOTA_RESET_INELIGIBLE_REASON_UNSPECIFIED", ""},
		{"BANKED_QUOTA_RESET_INELIGIBLE_REASON_USAGE_BELOW_THRESHOLD", "usage below threshold"},
		{"BANKED_QUOTA_RESET_INELIGIBLE_REASON_PLAN_MANAGER_ONLY", "plan manager only"},
	}
	for _, tc := range cases {
		if got := FormatBankedResetIneligibleReason(tc.in); got != tc.want {
			t.Errorf("FormatBankedResetIneligibleReason(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func BenchmarkRenderQuota(b *testing.B) {
	rem := 0.75
	groups := []QuotaGroup{
		{
			DisplayName: "Claude and GPT models",
			Buckets: []QuotaBucket{
				{
					Window:            "5h",
					RemainingFraction: &rem,
					ResetTime:         time.Now().Add(2 * time.Hour),
				},
			},
		},
	}
	detailed := []DetailedQuotaBucket{
		{
			ModelID:           "gemini-2.5-pro",
			RemainingFraction: &rem,
			ResetTime:         time.Now().Add(1 * time.Hour),
		},
		{
			ModelID:           "gemini-3.1-flash-image",
			RemainingFraction: &rem,
			ResetTime:         time.Now().Add(1 * time.Hour),
		},
	}

	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = RenderQuota(groups, detailed)
	}
}
