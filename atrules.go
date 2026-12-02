package estilo

import (
	"math"
	"strings"
)

const noBar = ordering(math.MaxInt)

type atRuleCheck struct {
	sheet     *Sheet
	atRules   func(name string) atRule
	variables bool
}

type scope struct {
	parent       string
	ruleContents blockContents
	declarations bool
	rules        bool
	atRules      bool
	topLevel     bool
	inStyleRule  bool
}

func checkAtRules(sheet *Sheet, dialect *Dialect) {
	if dialect.atRules == nil || len(sheet.Nodes) == 0 {
		return
	}

	check := &atRuleCheck{sheet: sheet, atRules: dialect.atRules, variables: dialect.Variables}
	topLevel := scope{
		declarations: dialect.TopLevelDeclarations,
		rules:        true,
		atRules:      true,
		topLevel:     true,
	}
	bar := noBar

	for index := range sheet.Nodes {
		node := &sheet.Nodes[index]

		order := check.node(node, topLevel)
		if order == unordered {
			continue
		}

		if order >= orderLeading && bar < order {
			check.report(node, ErrMisplacedAtRule)
		}

		if order == orderInterleaved {
			if bar != noBar {
				bar = min(bar, orderOrdinary)
			}

			continue
		}

		bar = min(bar, order)
	}
}

func (c *atRuleCheck) nodes(nodes []Node, around scope) {
	for index := range nodes {
		c.node(&nodes[index], around)
	}
}

func (c *atRuleCheck) node(node *Node, around scope) ordering {
	switch node.Kind {
	case AtRuleNode:
		return c.atRule(node, around)
	case RuleNode:
		if !around.rules {
			c.report(node, ErrMisplacedRule)
		}

		c.nodes(node.Children, around.ruleBlock())

		return orderOrdinary
	case DeclarationNode:
		if !around.declarations && !c.isVariable(node) {
			c.report(node, ErrMisplacedDeclaration)
		}

		return unordered
	default:
		return unordered
	}
}

func (c *atRuleCheck) atRule(node *Node, around scope) ordering {
	name := c.sheet.Source[node.Name.Start+len("@") : node.Name.End]
	rule := c.atRules(name)

	misplaced := c.misplaced(node, &rule, around)
	if misplaced {
		c.report(node, ErrMisplacedAtRule)
	}

	blockError := blockError(node, &rule)
	if blockError != "" {
		c.report(node, blockError)
	}

	c.nodes(node.Children, around.atRuleBlock(name, &rule))

	if misplaced || blockError != "" {
		return unordered
	}

	if node.Block == nil && rule.statementOrder != unordered {
		return rule.statementOrder
	}

	return rule.order
}

func (c *atRuleCheck) isVariable(node *Node) bool {
	name := c.sheet.Source[node.Name.Start:node.Name.End]

	return c.variables && (strings.HasPrefix(name, "$") || strings.Contains(name, ".$"))
}

func blockError(node *Node, rule *atRule) ErrorCode {
	if rule.block == blockRequired && node.Block == nil {
		return ErrMissingBlock
	}

	if rule.block == blockForbidden && node.Block != nil {
		return ErrUnexpectedBlock
	}

	return ""
}

func (c *atRuleCheck) misplaced(node *Node, rule *atRule, around scope) bool {
	if !around.admits(rule) {
		return true
	}

	switch rule.placement {
	case placedOutsideStyleRules:
		return around.inStyleRule
	case placedAtTopLevel:
		return !around.topLevel
	case placedFirst:
		return node.Start != c.sheet.Tokens[0].Start
	default:
		return false
	}
}

func (s scope) admits(rule *atRule) bool {
	if rule.within != nil {
		return namesInclude(rule.within, s.parent)
	}

	return s.atRules || rule.inDeclarations && s.declarations
}

func (s scope) atRuleBlock(name string, rule *atRule) scope {
	inner := scope{parent: name, inStyleRule: s.inStyleRule}

	switch rule.contents {
	case contentsInherited:
		inner.declarations, inner.rules, inner.atRules = s.declarations, s.rules,
			s.atRules
		inner.ruleContents = s.ruleContents

		return inner
	case contentsDeclarations:
		inner.declarations = true
	case contentsRules:
		inner.rules = true
	default:
		inner.declarations, inner.rules, inner.atRules = true, true, true
	}

	inner.ruleContents = rule.ruleContents

	return inner
}

func (s scope) ruleBlock() scope {
	inner := scope{inStyleRule: true}

	switch s.ruleContents {
	case contentsDeclarations:
		inner.declarations = true
	case contentsRules:
		inner.rules = true
	default:
		inner.declarations, inner.rules, inner.atRules = true, true, true
	}

	return inner
}

func (c *atRuleCheck) report(node *Node, code ErrorCode) {
	c.sheet.Errors = append(c.sheet.Errors, Error{Span: node.Span, Code: code})
}
