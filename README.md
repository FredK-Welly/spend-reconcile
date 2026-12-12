# spend-reconcile

**Read-only cloud & SaaS spend reconciliation, from your own billing exports.**

`spend-reconcile` reads exported billing CSV files locally and flags the
charges that quietly inflate a cloud bill: duplicate line items, unit-price
increases, idle seats and amount mismatches. It is a single Go binary with
zero dependencies.

- **Read-only by design.** It parses files you already exported. It never
  connects to a cloud account and never asks for credentials.
- **No network calls.** Everything runs offline on your machine.
- **We never handle, collect, or hold client funds.**

## Quickstart

```sh
go build -o spend-reconcile .
./spend-reconcile check examples/sample-cloud-spend.csv
```

Output on the bundled fictional sample (Acme Corp):

```text
Rows: 10
Total spend: $12,480.00

Anomalies found: 3 (+$480.00)
  [duplicate] 2026-11-01 AWS CloudWatch — identical charge appears 2 times (+$180.00)
  [idle-seats] 2026-11-01 SaaS DesignTool — 9 of 30 seats inactive (+$180.00)
  [price-increase] SaaS CollabSuite — unit price $10.00 -> $13.00 on 2026-11-01 (+$120.00)
```

## Input format

A CSV with a header row. Lines starting with `#` are comments.

```csv
date,provider,service,description,quantity,active_quantity,unit_price,amount
2026-11-01,AWS,EC2,Compute instances,1,1,7350.00,7350.00
2026-11-01,SaaS,DesignTool,Design seats,30,21,20.00,600.00
```

| Column | Meaning |
| --- | --- |
| `date` | Billing date, `YYYY-MM-DD` |
| `provider` | `AWS`, `GCP`, `Azure`, `SaaS`, or your own label |
| `service` | Service or product name |
| `description` | Optional free text |
| `quantity` | Units or seats billed |
| `active_quantity` | Optional. Units or seats actually in use |
| `unit_price` | Price per unit |
| `amount` | Billed amount for the line |

Export from your cloud console's billing or cost report, reshape the columns
to match, and run `check`. Include at least two months of rows for the same
service to surface unit-price increases.

## What it flags

- **duplicate** — the identical line item billed more than once.
- **price-increase** — a service's unit price rose versus its previous
  occurrence; impact is the difference times quantity.
- **idle-seats** — `active_quantity` below `quantity`; impact is the idle
  seats times unit price.
- **amount-mismatch** — billed amount differs from quantity × unit price.

## Mask before you share

Billing exports carry account ids, owner emails and names. The `mask`
subcommand prints a locally masked copy so you can share a file for review
without exposing them:

```sh
./spend-reconcile mask my-billing-export.csv > masked.csv
```

Columns named like `account_id`, `owner_email` or `name` are masked
wholesale; email addresses and long digit runs anywhere else are masked too.
The original file is never modified.

## Want a human review?

This tool catches the mechanical anomalies. If you want a person to review
your full cloud and SaaS spend — read-only, from your exports, with a written
reconciliation report — AuditPayOut offers that review for **$199**:
<https://auditpayout.com>

Questions: support@auditpayout.com

## License

MIT. See [LICENSE](LICENSE).
