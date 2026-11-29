package main

import (
	"context"
	"strings"

	"buf.build/go/bufplugin/check"
	"buf.build/go/bufplugin/check/checkutil"
	"google.golang.org/protobuf/reflect/protoreflect"
)

// start: buf-lint-rule
const (
	ruleID                  = "REQUEST_USER_METADATA_FIELD_15"
	userMetadataFullName    = protoreflect.FullName("gateway.v1.UserMetadata")
	userMetadataFieldNumber = protoreflect.FieldNumber(15)
)

var spec = &check.Spec{
	Rules: []*check.RuleSpec{
		{
			ID:      ruleID,
			Default: true,
			Purpose: "Checks that every *Request message declares singular gateway.v1.UserMetadata at field number 15 and does not reuse field 15 for any other type.",
			Type:    check.RuleTypeLint,
			Handler: checkutil.NewMessageRuleHandler(checkRequestUserMetadata, checkutil.WithoutImports()),
		},
	},
}

func main() {
	check.Main(spec)
}

func checkRequestUserMetadata(
	_ context.Context,
	rw check.ResponseWriter,
	_ check.Request,
	msg protoreflect.MessageDescriptor,
) error {
	if msg.IsMapEntry() || !strings.HasSuffix(string(msg.Name()), "Request") {
		return nil
	}

	f15 := msg.Fields().ByNumber(userMetadataFieldNumber)
	if f15 == nil {
		rw.AddAnnotation(
			check.WithDescriptor(msg),
			check.WithMessagef(
				"Request message %q must define singular %s at field number %d.",
				msg.Name(), userMetadataFullName, userMetadataFieldNumber,
			),
		)
	} else if !isSingularUserMetadata(f15) {
		rw.AddAnnotation(
			check.WithDescriptor(f15),
			check.WithMessagef(
				"Field %d (%q) on request message %q must have singular type %s.",
				userMetadataFieldNumber, f15.Name(), msg.Name(), userMetadataFullName,
			),
		)
	}

	// Reject gateway.v1.UserMetadata at any other field number on a request message.
	fields := msg.Fields()
	for i := range fields.Len() {
		f := fields.Get(i)
		if f.Number() == userMetadataFieldNumber {
			continue
		}
		if usesUserMetadata(f) {
			rw.AddAnnotation(
				check.WithDescriptor(f),
				check.WithMessagef(
					"Field %q on request message %q places %s at field %d; it must be field %d.",
					f.Name(), msg.Name(), userMetadataFullName, f.Number(), userMetadataFieldNumber,
				),
			)
		}
	}

	return nil
}

func isSingularUserMetadata(f protoreflect.FieldDescriptor) bool {
	return !f.IsList() && !f.IsMap() &&
		f.Kind() == protoreflect.MessageKind &&
		f.Message().FullName() == userMetadataFullName
}

func usesUserMetadata(f protoreflect.FieldDescriptor) bool {
	if f.IsMap() {
		val := f.MapValue()
		return val.Kind() == protoreflect.MessageKind && val.Message().FullName() == userMetadataFullName
	}
	return f.Kind() == protoreflect.MessageKind && f.Message().FullName() == userMetadataFullName
}
// end: buf-lint-rule
