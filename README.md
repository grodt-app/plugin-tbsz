# plugin-tbsz

Grodt's plugin for the Hungarian long-term investment account (TBSZ, tartós befektetési számla). You mark a brokerage account as a TBSZ, and the plugin follows its lock periods, locked sum and lock yield, and the tax due if it is broken. It needs a Grodt with plugin API 2 (SDK v2, the Account panel and the Navigation entry).

## Install

1. Download `tbsz-vX.Y.Z.tar.gz` from the repository's release.
2. Unpack it into Grodt's plugin folder (`/plugins` in the container, `PLUGINS_DIR` otherwise):
   `tar -C /path/to/plugins -xzf tbsz-vX.Y.Z.tar.gz`. This gives `plugins/tbsz/manifest.json` and
   `plugins/tbsz/bin/<os>-<arch>`.
3. Within a few seconds the plugin shows on the Plugins page. Each user enables it for themselves.

To update, replace the folder with the new release's. To remove, delete the folder.

## What it does

A TBSZ is a mark on one account. The plugin reads the account's ledger as it is and shows figures from it. It writes no transaction, and it checks none.

- **The "TBSZ" tab** (the Navigation entry) opens with a header whose + marks an account as a TBSZ. Below it, when a TBSZ runs with figures, two headline figures show the market value of those TBSZs and the tax estimated if they were all broken today. Then one section per collection year, newest first, carries the year's phase as its badge when all its TBSZs are in the same phase. Each row shows the account, its brokerage (and its phase, when the year has no badge), its value and the tax on that value — or, for a re-contract not yet known from, the day its locked sum is known from — and opens the TBSZ's page. With no TBSZ yet, a line says what a TBSZ is, with a button to mark an account.
- **A TBSZ's page and the Account panel** show the same figures in groups: its state, the locked sum and lock yield, the tax if broken today (Szja and szocho, each with its rate), the next milestone with its date, rates and the tax then on today's yield, the dates the collection year, the three-year period and the five-year period end, and the rows the locked sum came from. A page is headed by the account, its brokerage and the TBSZ year, with the phase as a chip; the panel heads it with the TBSZ year and its phase, and ends with buttons for Settings and Remove, as a page's header menu does.
- **After a break or an end,** the figures are fixed: the locked sum, the lock yield and the tax of the day it broke or ended. The plugin shows nothing more for it. Later gains are taxed outside the TBSZ.
- **The year-3 partial exit** shows its fixed figures: the part taken, its share of the account, its lock yield and its tax.
- **A re-contract** and its old TBSZ link to each other — a link from a page opens a page, from a panel a panel. Until the old TBSZ's last day, a re-contract in the same account has no figures, only the day its locked sum is known from.
- **Every figure is an estimate.** The tab, pages and panels say so, and say what they left out, such as a holding the core cannot value or a missing rate.

## Marking an account

Press the + on the "TBSZ" tab — or "Mark an account as TBSZ" there, when you have none yet — and marking opens in a sheet. Choose the account and type the collection year. Once both are given, the form shows the settings as they start for that account and year, in a group titled "At year 3", followed by "Re-contracted from" when one can be named. A TBSZ has these settings, which you can change at any time:

| Setting | Options | Starts as |
|---|---|---|
| Extension at year 3 | Automatic, Needs a new contract | What the user's latest TBSZ at the same brokerage has, else Automatic |
| Extended at year 3 | Whole, In part, No | Whole for Automatic, No for Needs a new contract |
| Signed by 31 Dec 2024 | Yes, No | Yes when the collection year is 2024 or earlier |
| Re-contracted from | None, or an older TBSZ of the user | None |

"Re-contracted from" shows only when the user has a TBSZ it can be re-contracted from. "Signed by 31 Dec 2024" decides szocho.

"Settings" — in a TBSZ page's header menu, or at the foot of its panel — opens in a sheet titled "Settings of TBSZ" and its year. It shows the three settings in the "At year 3" group, and "Re-contracted from" when the TBSZ names one or could name one, and saving keeps them as marking merges them.

"Remove" — the danger item of a page's header menu, or the panel's second button — asks first, naming the TBSZ and its account: "The account stays as it is, with all its transactions; only its mark as a TBSZ is removed." Confirming deletes only the mark; nothing in the account or its transactions changes. A TBSZ that another names as re-contracted from cannot be removed until that one is removed, or its "Re-contracted from" is set to None; the plugin then says so instead of removing it.

Marking refuses, beside the field:

- an account that is not chosen, or a collection year that is not from 2010 to the current year;
- a second TBSZ of the same collection year on the account;
- a TBSZ whose lock periods overlap another TBSZ's of the same account. An account holds one TBSZ at a time, and a second only as a re-contract of the first;
- a "Re-contracted from" that is not a TBSZ of the user whose collection year is five years older, that ends at year 3, that is broken, or that another TBSZ already names. Only a TBSZ that reaches its five-year end can be re-contracted.

## Recording what happened

The plugin has no forms for these. You record them in the core's own forms, in the account, with their real dates, and the figures follow the ledger.

- **A break.** Any withdrawal from the account before the end of the five-year period breaks the TBSZ for the whole account. This includes a transfer out to another account, a sale paid out, and income paid out. The first such day is the break, and the lock yield is fixed on that day. The one exception is the year-3 partial exit.
- **The year-3 partial exit.** Set "Extended at year 3" to "In part". Then withdraw the part taken on 31 December of year 3 (the collection year plus three). The TBSZ runs on with the rest. With "Whole", money withdrawn on that day breaks the TBSZ at 10 % (+8 %). With "No", it is the end at year 3.
- **A re-contract.** Mark the new TBSZ with the collection year of the old one plus five, and set "Re-contracted from" to the old one. Then move what you keep:
  - **In the same account,** do nothing: the account at the end of the old TBSZ's last day is what came across.
  - **In another account,** record transfers from the old account into the new one, dated the old TBSZ's last day (31 December of the fifth year after its collection year). Transfers dated later are not in the new collection year, and the locked sum is short.

  The plugin writes no transfer. You can move the whole or a part.

## The rules in short

By the day the income arises (rule 8):

| Day | Szja | Szocho, signed after 31 Dec 2024 | Szocho, signed by 31 Dec 2024 |
|---|---|---|---|
| Up to 30 December Y+3 | 15 % | 13 % | 0 |
| 31 December Y+3 to 30 December Y+5 | 10 % | 8 % | 0 |
| 31 December Y+5 | 0 | 0 | 0 |

Y is the collection year. A day before 2016 takes 16 % Szja instead of 15 %. Each tax is rounded to whole forints on its own.

- **Locked sum.** The money paid in, dated in the collection year, each row in forints at the core's rate of its day. Paid in is deposits, transfers in from another account and buys paid from outside. It is never typed in. A deposit after the collection year is in the value but not in the locked sum, so it counts as lock yield. A re-contract's locked sum is what came from the old TBSZ on its last day, the higher of value and cost for each holding, plus any other money paid in during its collection year.
- **Lock yield.** On a day: the account's value at the end of the day in forints (every holding as the core values it, plus its cash), plus the money withdrawn that day, minus the locked sum. Income earned inside the account is part of it. The tax is on the lock yield, or zero when it is negative. Each TBSZ stands alone, with no loss offset.
- **Rates.** The core's ECB-based exchange rates are used. The figures are an estimate, not tax advice.

## What it does not do

- It checks nothing and warns about nothing on a TBSZ account. It refuses, hides and warns about no transaction.
- It does not check the 25,000 Ft floors the law sets.
- A transfer of everything to another provider shows as a break. Moving a TBSZ between providers is not modelled yet.
- It uses the ECB-based rates of the core, not the MNB's rates the law names.
- It applies no Kincstár cost floor to bonds. Bonds are valued as the core values them.
- It shows no figure for gains after the end or the break. Those are taxed outside the TBSZ.
- It does not model the exclusion for securities received without payment (Szja 67/A. § (9)).
- A TBSZ that holds a holding the core cannot value, or lacks a rate, shows partial figures, and says so.

## Development

The SDK `github.com/grodt-app/grodt/sdk` lives in the `sdk/` folder of the `grodt-app/grodt` repository. This plugin needs SDK v1 and plugin API 2 (`apiVersion` 2 in `manifest.json`). `go.mod` requires it by its tag (`v1.0.0`, tag `sdk/v1.0.0`). Until that tag exists, or to build against an SDK you are changing, use a **Go workspace that is not committed** (`go.work` is in `.gitignore`):

```sh
cat > go.work <<'EOF'
go 1.27.5

use .

replace github.com/grodt-app/grodt/sdk => /path/to/grodt/sdk
EOF
```

`go.mod` therefore never carries a `replace`, and nothing has to be taken out before a release. Without a `go.work` file, Go fetches the SDK by its tag.

Checks, all run on your machine before you push:

```sh
gofmt -l .                  # prints nothing
go vet ./...
go test ./...
go tool grodt-plugin build . # bin/linux-arm64, bin/linux-amd64, bin/darwin-arm64
```

## Release

1. In `grodt`, the SDK's tag `sdk/v1.0.0` (or newer) must exist.
2. Here, ignoring any `go.work`: `GOWORK=off go get github.com/grodt-app/grodt/sdk@v1.0.0 && GOWORK=off go mod tidy`. This sets the required version and writes the SDK's checksums into `go.sum`. Commit both files.
3. Set `version` in `manifest.json` to the new version, for example `0.1.0`, and commit.
4. Add a section `## X.Y.Z` to `CHANGELOG.md` with what changed, and commit: the release workflow fails without it.
5. Tag and push: `git tag v0.1.0 && git push origin v0.1.0`.

The workflow `release.yml` checks that the tag is `v` plus the manifest's version. It runs vet and the tests, builds the three binaries with `go tool grodt-plugin build .`, and attaches `tbsz-v0.1.0.tar.gz` (the folder `tbsz/` with `manifest.json` and `bin/`) to the release. The workflow `ci.yml` runs the same checks on every push and pull request to `main` and on demand.

## License

MIT: see [LICENSE](LICENSE).
