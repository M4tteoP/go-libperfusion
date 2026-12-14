// Copyright 2023 Juan Pablo Tosso and the OWASP Coraza contributors
// SPDX-License-Identifier: Apache-2.0

// Adapted from sqli.go and xss.go of github.com/corazawaf/coraza-wasilibs.

package wafbench

import (
	"github.com/corazawaf/coraza/v3/experimental/plugins"
	"github.com/corazawaf/coraza/v3/experimental/plugins/plugintypes"
)

// register replaces Coraza's detectSQLi and detectXSS operators, the way
// coraza-wasilibs does, with ones calling the given functions. Which ones is
// chosen with a build tag: see the impl_*_test.go files. With the
// wafbench_libinjection_go tag nothing is registered, and Coraza runs its
// own operators, which use libinjection-go.
func register(isSQLi func(string) (bool, string), isXSS func(string) bool) {
	plugins.RegisterOperator("detectSQLi", func(plugintypes.OperatorOptions) (plugintypes.Operator, error) {
		return &detectSQLi{isSQLi: isSQLi}, nil
	})
	plugins.RegisterOperator("detectXSS", func(plugintypes.OperatorOptions) (plugintypes.Operator, error) {
		return &detectXSS{isXSS: isXSS}, nil
	})
}

type detectSQLi struct {
	isSQLi func(string) (bool, string)
}

var _ plugintypes.Operator = (*detectSQLi)(nil)

func (o *detectSQLi) Evaluate(tx plugintypes.TransactionState, value string) bool {
	res, fingerprint := o.isSQLi(value)
	if !res {
		return false
	}
	tx.CaptureField(0, fingerprint)
	return true
}

type detectXSS struct {
	isXSS func(string) bool
}

var _ plugintypes.Operator = (*detectXSS)(nil)

func (o *detectXSS) Evaluate(_ plugintypes.TransactionState, value string) bool {
	return o.isXSS(value)
}
