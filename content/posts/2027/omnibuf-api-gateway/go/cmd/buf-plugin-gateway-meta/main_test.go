package main

import (
	"os"
	"path/filepath"
	"testing"

	"buf.build/go/bufplugin/check/checktest"
)

func TestSpec(t *testing.T) {
	t.Parallel()
	checktest.SpecTest(t, spec)
}

func TestGatewayProtoPassesLint(t *testing.T) {
	t.Parallel()
	checktest.CheckTest{
		Spec: spec,
		Request: &checktest.RequestSpec{
			Files: &checktest.ProtoFileSpec{
				DirPaths:  []string{"../../proto"},
				FilePaths: []string{"gateway/v1/gateway.proto"},
			},
		},
	}.Run(t)
}

func TestRequestUserMetadataViolations(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	protoPath := filepath.Join(dir, "gateway", "v1", "bad.proto")
	if err := os.MkdirAll(filepath.Dir(protoPath), 0o755); err != nil {
		t.Fatal(err)
	}

	const badProto = `syntax = "proto3";

package gateway.v1;

message UserMetadata {
  string user_id = 1;
}

message OtherMeta {
  string trace_id = 1;
}

// Non-request messages are ignored even if they use field 15.
message OrderItem {
  string sku = 1;
  string note = 15;
}

// Valid request message.
message ValidRequest {
  string order_id = 1;
  UserMetadata user_meta = 15;
}

// Violation 1: missing field 15.
message MissingMetaRequest {
  string order_id = 1;
}

// Violation 2: field 15 is a string instead of gateway.v1.UserMetadata.
message DiscountCodeRequest {
  string order_id = 1;
  string discount_code = 15;
}

// Violation 3: field 15 is another message type.
message WrongMessageTypeRequest {
  string order_id = 1;
  OtherMeta user_meta = 15;
}

// Violation 4: field 15 is repeated UserMetadata instead of singular.
message RepeatedMetaRequest {
  string order_id = 1;
  repeated UserMetadata user_meta = 15;
}

// Violation 5: UserMetadata placed at field 9 (also missing field 15).
message WrongNumberRequest {
  string order_id = 1;
  UserMetadata user_meta = 9;
}
`
	if err := os.WriteFile(protoPath, []byte(badProto), 0o644); err != nil {
		t.Fatal(err)
	}

	checktest.CheckTest{
		Spec: spec,
		Request: &checktest.RequestSpec{
			Files: &checktest.ProtoFileSpec{
				DirPaths:  []string{dir},
				FilePaths: []string{"gateway/v1/bad.proto"},
			},
		},
		ExpectedAnnotations: []checktest.ExpectedAnnotation{
			{
				RuleID:  ruleID,
				Message: `Request message "MissingMetaRequest" must define singular gateway.v1.UserMetadata at field number 15.`,
				FileLocation: &checktest.ExpectedFileLocation{
					FileName:    "gateway/v1/bad.proto",
					StartLine:   25,
					StartColumn: 0,
					EndLine:     27,
					EndColumn:   1,
				},
			},
			{
				RuleID:  ruleID,
				Message: `Field 15 ("discount_code") on request message "DiscountCodeRequest" must have singular type gateway.v1.UserMetadata.`,
				FileLocation: &checktest.ExpectedFileLocation{
					FileName:    "gateway/v1/bad.proto",
					StartLine:   32,
					StartColumn: 2,
					EndLine:     32,
					EndColumn:   28,
				},
			},
			{
				RuleID:  ruleID,
				Message: `Field 15 ("user_meta") on request message "WrongMessageTypeRequest" must have singular type gateway.v1.UserMetadata.`,
				FileLocation: &checktest.ExpectedFileLocation{
					FileName:    "gateway/v1/bad.proto",
					StartLine:   38,
					StartColumn: 2,
					EndLine:     38,
					EndColumn:   27,
				},
			},
			{
				RuleID:  ruleID,
				Message: `Field 15 ("user_meta") on request message "RepeatedMetaRequest" must have singular type gateway.v1.UserMetadata.`,
				FileLocation: &checktest.ExpectedFileLocation{
					FileName:    "gateway/v1/bad.proto",
					StartLine:   44,
					StartColumn: 2,
					EndLine:     44,
					EndColumn:   39,
				},
			},
			{
				RuleID:  ruleID,
				Message: `Request message "WrongNumberRequest" must define singular gateway.v1.UserMetadata at field number 15.`,
				FileLocation: &checktest.ExpectedFileLocation{
					FileName:    "gateway/v1/bad.proto",
					StartLine:   48,
					StartColumn: 0,
					EndLine:     51,
					EndColumn:   1,
				},
			},
			{
				RuleID:  ruleID,
				Message: `Field "user_meta" on request message "WrongNumberRequest" places gateway.v1.UserMetadata at field 9; it must be field 15.`,
				FileLocation: &checktest.ExpectedFileLocation{
					FileName:    "gateway/v1/bad.proto",
					StartLine:   50,
					StartColumn: 2,
					EndLine:     50,
					EndColumn:   29,
				},
			},
		},
	}.Run(t)
}
