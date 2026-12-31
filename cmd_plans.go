package main

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/internetdata/cli/v2/lib"
	internetdata "github.com/internetdata/sdk-go/v3"
	"github.com/spf13/pflag"
)

func printHelpPlans() {
	fmt.Printf(
		`Usage: %[1]s plans [<opts>]

Aliases: plan

Description:
  The plans on sale, their prices, the plan your organization is on, and a
  payment link for each price.

  Opening a payment link takes you to the console to review the charge and pay;
  this command never makes a payment. Any active API key may run it.

Examples:
  $ %[1]s plans
  $ %[1]s plans --json

Options:
  --json, -j
    output the API's answer as JSON.
  --retries <n>
    retries per request.
  --help, -h
    show help.
`, progBase)
}

func cmdPlans() error {
	var fJSON bool
	globalFlags()
	lookupFlags()
	pflag.BoolVarP(&fJSON, "json", "j", false, "output JSON.")
	args := parseSubFlags()

	if fHelp {
		printHelpPlans()
		return nil
	}
	if len(args) > 0 {
		return fmt.Errorf("`%s plans` takes no argument, and got %q", progBase, args[0])
	}
	var flagErr error
	pflag.Visit(func(f *pflag.Flag) {
		if flagErr == nil && f.Value.Type() != "bool" && strings.TrimSpace(f.Value.String()) == "" {
			flagErr = fmt.Errorf("--%s is empty", f.Name)
		}
	})
	if flagErr != nil {
		return flagErr
	}

	fNoCache = true
	client, err := NewClient()
	if err != nil {
		return err
	}
	defer client.Close()
	if err := client.requireKey("plans"); err != nil {
		return err
	}
	r, err := client.api.Billing.Plans(context.Background())
	if err != nil {
		return explainAccount(err, permission{}, nil)
	}
	if fJSON {
		return emitJSON(r)
	}
	return printPlans(r, billingURL(gConfig.ResolveBaseURL()))
}

func printPlans(r *internetdata.BillingPlans, billing string) error {
	fmt.Printf("current    %s\n", planLabel(r.Current.Name, r.Current.Interval))
	if r.Scheduled != nil {
		line := planLabel(r.Scheduled.Name, r.Scheduled.Interval)
		if r.Scheduled.EffectiveAt != nil {
			line += ", on " + r.Scheduled.EffectiveAt.UTC().Format(time.RFC3339)
		}
		fmt.Printf("scheduled  %s\n", line)
	}
	if reason := deref(r.BlockedBy); reason != "" {
		switch reason {
		case "BILLING":
			fmt.Printf("note       no payment links: open Billing in the console first (%s)\n", billing)
		case "MANAGED":
			fmt.Println("note       no payment links: this organization's plan is managed outside self-serve billing")
		default:
			fmt.Printf("note       no payment links (%s)\n", lib.Printable(reason))
		}
	}
	if len(r.Plans) == 0 {
		fmt.Println("\nno plans listed")
		return nil
	}

	fmt.Println()
	w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, "PLAN\tTIER\tREQUESTS/MO\tOVERAGE\tPRICE\tPAY")
	currentInterval := deref(r.Current.Interval)
	for _, p := range r.Plans {
		overage := ""
		if p.OverageCentsPer1000 != nil {
			overage = formatOverage(*p.OverageCentsPer1000, r.Currency)
		}
		if len(p.Prices) == 0 {
			fmt.Fprintf(w, "%s\t%s\t%s\t%s\t\t\n",
				lib.Printable(p.Name), lib.Printable(p.Tier), humanCount(p.RequestsPerMonth), overage)
			continue
		}
		for _, price := range p.Prices {
			priceText := formatPrice(price.AmountCents, r.Currency) + "/" + lib.Printable(price.Interval)
			pay := ""
			if url := deref(price.PaymentURL); url != "" {
				pay = lib.Printable(url)
			} else if p.Key == r.Current.Key && currentInterval == price.Interval {
				pay = "(current)"
			}
			fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\t%s\n",
				lib.Printable(p.Name), lib.Printable(p.Tier), humanCount(p.RequestsPerMonth),
				overage, priceText, pay)
		}
	}
	return w.Flush()
}

func planLabel(name string, interval *string) string {
	out := lib.Printable(name)
	if v := deref(interval); v != "" {
		out += " (" + lib.Printable(v) + ")"
	}
	return out
}

func formatPrice(cents int64, currency string) string {
	sign := ""
	if cents < 0 {
		sign = "-"
		cents = -cents
	}
	amount := humanCount(cents / 100)
	if rem := cents % 100; rem != 0 {
		amount = fmt.Sprintf("%s.%02d", amount, rem)
	}
	if strings.EqualFold(currency, "USD") {
		return sign + "$" + amount
	}
	if currency == "" {
		return sign + amount
	}
	return sign + amount + " " + strings.ToUpper(currency)
}

func formatOverage(cents float64, currency string) string {
	text := strconv.FormatFloat(cents/100, 'f', -1, 64)
	if !strings.Contains(text, ".") {
		text += ".00"
	} else if _, frac, _ := strings.Cut(text, "."); len(frac) < 2 {
		text += strings.Repeat("0", 2-len(frac))
	}
	if strings.EqualFold(currency, "USD") {
		return "$" + text + "/1,000"
	}
	if currency == "" {
		return text + "/1,000"
	}
	return text + " " + strings.ToUpper(currency) + "/1,000"
}
