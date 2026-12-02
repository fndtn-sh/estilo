package estilo_test

import (
	"fmt"
	"strings"

	"github.com/fndtn-sh/estilo"
)

func Example() {
	sheet := estilo.Parse(`.card {
  color: red;
  &:hover { color: blue !important }
}
@import "theme.css";`, estilo.CSS())

	for node := range sheet.All() {
		fmt.Printf("%s %q %q\n", node.Kind, sheet.Text(node.Name), sheet.PreludeText(node))
	}

	for _, found := range sheet.Errors {
		fmt.Printf("%s %q\n", found.Code, sheet.Text(found.Span))
	}
	// Output:
	// rule "" ".card"
	// declaration "color" "red"
	// rule "" "&:hover"
	// declaration "color" "blue"
	// at-rule "@import" "\"theme.css\""
	// misplaced-at-rule "@import \"theme.css\";"
}

func ExampleSheet_Calls() {
	host := `<template><p class="title">Hi</p></template>
<style>
.title { color: v-bind(color); width: calc(1px + v-bind('size.width')); }
</style>`
	within := estilo.Span{
		Start: strings.Index(host, "<style>") + len("<style>"),
		End:   strings.Index(host, "</style>"),
	}
	sheet := estilo.ParseWithin(host, within, estilo.CSS())

	for node := range sheet.All() {
		if node.Kind != estilo.DeclarationNode {
			continue
		}

		for call := range sheet.Calls(node.Prelude) {
			if sheet.Text(call.Name) != "v-bind" {
				continue
			}

			fmt.Printf(
				"%s at byte %d of the host\n",
				sheet.Text(call.Arguments),
				call.Arguments.Start,
			)
		}
	}
	// Output:
	// color at byte 76 of the host
	// size.width at byte 110 of the host
}

func ExampleSheet_Classes() {
	host := `<template><p :class="$style.title">Hi</p></template>
<style module>
.title { color: red }
:global(.dark) .title.\31 st { color: white }
</style>`
	within := estilo.Span{
		Start: strings.Index(host, "<style module>") + len("<style module>"),
		End:   strings.Index(host, "</style>"),
	}
	sheet := estilo.ParseWithin(host, within, estilo.CSS())

	for name := range sheet.Classes("global") {
		fmt.Printf("%s at byte %d of the host\n", estilo.Unescape(sheet.Text(name)), name.Start)
	}
	// Output:
	// title at byte 69 of the host
	// title at byte 106 of the host
	// 1st at byte 112 of the host
}

func ExampleSheet_Normalized() {
	sheet := estilo.Parse(`:root {
  --font: "Inter",  /* default */ sans-serif;
  font-family: "Inter",  /* default */
    sans-serif;
}`, estilo.CSS())

	for node := range sheet.All() {
		if node.Kind != estilo.DeclarationNode {
			continue
		}

		fmt.Printf("%s: %s\n", sheet.Text(node.Name), sheet.Normalized(node.Span))
		fmt.Printf("%s value: %s\n", sheet.Text(node.Name), sheet.PreludeText(node))
	}
	// Output:
	// --font: --font: "Inter", sans-serif;
	// --font value: "Inter",  /* default */ sans-serif
	// font-family: font-family: "Inter", sans-serif;
	// font-family value: "Inter", sans-serif
}
