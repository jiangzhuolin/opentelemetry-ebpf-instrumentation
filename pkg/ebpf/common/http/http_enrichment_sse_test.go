// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package ebpfcommon

import (
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"go.opentelemetry.io/obi/pkg/appolly/app/request"
	"go.opentelemetry.io/obi/pkg/config"
)

func TestSSEContentType(t *testing.T) {
	assert.True(t, isSSEContentType("text/event-stream"))
	assert.True(t, isSSEContentType("text/event-stream; charset=utf-8"))
	assert.False(t, isSSEContentType("application/json"))
	assert.False(t, isSSEContentType("text/plain"))
	assert.False(t, isSSEContentType(""))
}

func TestProcessBodyIncludesSSEResponseOnly(t *testing.T) {
	body := "event: message\n" +
		"data: {\"content\":\"hello\"}\n\n" +
		"data: [DONE]\n\n"
	enricher := &HTTPEnricher{
		policy: config.HTTPParsingPolicy{
			DefaultAction: config.HTTPParsingDefaultAction{
				Body: config.HTTPParsingActionInclude,
			},
		},
	}
	headers := http.Header{
		"Content-Type": []string{"text/event-stream; charset=utf-8"},
	}
	readBody := func() ([]byte, error) {
		return []byte(body), nil
	}

	assert.Equal(
		t,
		body,
		enricher.processBody(
			headers,
			readBody,
			config.HTTPParsingScopeResponse,
			&request.Span{},
		),
	)
	assert.Empty(
		t,
		enricher.processBody(
			headers,
			readBody,
			config.HTTPParsingScopeRequest,
			&request.Span{},
		),
	)
}

func TestObfuscateSSEBody(t *testing.T) {
	body := "id: 1\r\n" +
		"event: message\r\n" +
		"data: {\"content\":\"hello\",\"debug_secret\":\"secret\"}\r\n\r\n" +
		"data: [DONE]\r\n\r\n"

	result := obfuscateSSEBody(
		[]byte(body),
		[]bodyObfuscation{{
			path:              jp("$.debug_secret"),
			obfuscationString: "***",
		}},
	)

	assert.NotContains(t, result, `"secret"`)
	assert.Contains(t, result, `"debug_secret":"***"`)
	assert.Contains(t, result, `"content":"hello"`)
	assert.Contains(t, result, "data: [DONE]\r\n")
	assert.True(t, strings.HasPrefix(result, "id: 1\r\nevent: message\r\n"))
	assert.True(t, strings.HasSuffix(result, "\r\n\r\n"))
}

func TestProcessBodyKeepsPartialSSEOnReadError(t *testing.T) {
	body := "data: {\"content\":\"partial\"}\n"
	enricher := &HTTPEnricher{
		policy: config.HTTPParsingPolicy{
			DefaultAction: config.HTTPParsingDefaultAction{
				Body: config.HTTPParsingActionInclude,
			},
		},
	}
	headers := http.Header{"Content-Type": []string{"text/event-stream"}}
	got := enricher.processBody(
		headers,
		func() ([]byte, error) { return []byte(body), io.ErrUnexpectedEOF },
		config.HTTPParsingScopeResponse,
		&request.Span{},
	)
	require.Equal(t, body, got)
}
