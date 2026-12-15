# DUPAdesk — DPWH Detailed Estimate Builder

A free, single-binary tool that builds a **Detailed Unit Price Analysis** and an **abstract of bid** for Philippine public-works bidding, and does the one thing a spreadsheet keeps getting wrong: it makes the arithmetic chain **reconcile, end to end, in exact centavos**.

It runs on your own machine, serves a small web interface from the binary itself, and stores everything in one local JSON file. Nothing is sent anywhere.

Part of [Open MSME](https://sreenivas-sadhu-prabhakara.github.io/openmsme/) — free tools for micro and small businesses in India and the Philippines.

---

## Read this before anything else

This tool ships **no pay-item constants and no OCM or profit ceiling figures**, and the sheets it produces are **not** the prescribed forms. Each of those is a deliberate refusal, and each one is explained below. If you were looking for a tool that comes pre-loaded with the Blue Book, this is not it — and you should be suspicious of one that claims to be, because the number that looks authoritative and is wrong is the one that loses the bid.

## What it does

A detailed unit price analysis is a chain, and every link has to hold:

```
quantity × the pay item's constants
  → labour + equipment + materials   = DIRECT COST
  → + OCM                            (of the base your issuance prescribes)
  → + profit                         (of the base your issuance prescribes)
  = total cost for the quantity
  ÷ quantity                         = UNIT PRICE      (rounded to the centavo)
  × quantity                         = EXTENDED AMOUNT (what goes on the bid form)
  summed over every pay item          = THE ABSTRACT TOTAL
```

The tool does that chain, in integer centavos, and shows every step of it:

- **Every unit price carries its full derivation.** Not "₱613.60" but "2 labourers × 10 hr (= 100 cu.m ÷ 10 cu.m per hr) = 20 hr × ₱100.00/hr = ₱2,000.00", line by line, through the subtotals and the markups to the unit price. A bids and awards committee can ask where a figure came from, and an estimator who can only say "the software said so" is an estimator in trouble.
- **The abstract total is the sum of the extended amounts and nothing else.** It is never stored, never accumulated, never carried over from a previous version — it is re-added from the rows every time, and the sheet prints that re-addition beside it so you can see that it agrees. A test adds the rows up independently and compares.
- **Nothing is ever priced on missing data.** A pay item the library cannot price carries *no unit price at all* — not ₱0.00. A nought on a bid form is an offer to do the work for nothing and you would be held to it.
- **An incomplete total says so, where the total is.** If one pay item could not be priced, the total is labelled `TOTAL (INCOMPLETE — 1 item not priced)` on the screen, in the text sheet and in the spreadsheet, with the missing item named. A total that is quietly short by the cost of one item is how a contractor underbids a job.

## Who it's for

Philippine contractors and estimators — the small and medium firms bidding on barangay and municipal works, where the person pricing the bid is also the person running the site, and the DUPA is built by hand in a spreadsheet the night before the deadline.

## The named rules it implements — and the ones it refuses to guess

| What | How this tool handles it |
| --- | --- |
| **DPWH Blue Book pay-item constants** (labour, equipment and material constants per unit of output) | **Not shipped.** The library is a file you populate from your own copy. Every item must record its source and edition before it can be saved. |
| **OCM and profit ceilings** — prescribed maximums that vary by contract amount | **Not shipped.** You enter the brackets from the issuance current for your bid, each with the issuance it came from. The tool flags a markup over the ceiling and blocks the estimate; it never clamps your figure to the cap and never lets it quietly through. |
| **What the markups are taken of** — direct cost, or direct cost plus OCM | **You set it.** Both conventions are in circulation and they give different totals, so the tool asserts neither. Every sheet prints which one was used. |
| **The prescribed DUPA and abstract-of-bid forms** | **Not reproduced.** The sheets use this tool's own working layout. Check the columns, headings and signature blocks against the forms in the bidding documents your procuring entity issued under **Republic Act No. 9184**, the Government Procurement Reform Act, before you submit anything. |
| **Money and quantity arithmetic** | Integer centavos and exact thousandths of a unit. Never a binary float. Rounding is **half away from zero to the nearest centavo**, applied at the unit price first — see below. |

**Republic Act No. 9184** and the **DPWH Blue Book** are real, and this README names them. No section number, no cap percentage, no pay-item code and no rate appears anywhere in this repository, because none of them could be sourced with confidence — and an invented one is worse than none.

### Why the pay-item library ships empty

The constants behind a DUPA — how many crew-hours a cubic metre takes, how many bags of cement go into it — come from the DPWH standard pay items and the department's cost-estimate references, which contractors know collectively as the Blue Book. They are revised.

This tool cannot verify one of them against a current issuance. A plausible invented breakdown would be the worst thing it could produce: a confident, fully derived, signed-looking DUPA that is simply wrong — and the contractor would not find out until the bid was lost, or worse, won at a loss. **An empty library you have to fill in is safe. A filled one you did not check is not.**

So each pay item you enter carries three fields that are not optional:

- **Source** — where you read the constants, in your own words.
- **Edition** — which edition or issuance that was.
- **Verified** — whether you have checked this item against that copy yourself.

Source and edition are required to save an item. An unverified item can be saved and priced, but everything derived from it is stamped **DRAFT** and the tool will not call the estimate ready. Importing a library file marks every item in it unverified whatever the file says, because a file cannot confirm its own constants.

### Why the ceilings are yours too

OCM and profit in Philippine public works are not a matter of what you feel like charging: there are prescribed maximum percentages, and they differ by the amount of the contract, because fixed overhead does not shrink with the job. Those percentages are set by departmental issuance and revised, and a wrong ceiling here either gets a bid rejected for exceeding a cap or leaves money on the table.

So the ceiling table is one you fill in, bracket by bracket, each recording the issuance you read it in. Then:

- A markup **above** the ceiling you configured is **reported and blocks the estimate**. It is not quietly reduced to the cap — a markup you did not type is one you cannot account for — and it is not quietly accepted.
- If **no bracket covers your contract amount** (the table is empty, or has a gap), the tool says exactly that. It never reads "no ceiling found" as "no ceiling exceeded".

### Rounding, stated once and tested

Money is held in whole centavos. Every division and percentage rounds **half away from zero** to the nearest centavo — ordinary commercial rounding, where 0.5 goes up. There is one rounding function in the tool and it is tested on its boundaries.

The **unit price is rounded first**, and the extended amount is that rounded unit price multiplied by the quantity. This is the unit-price basis. It matters, because the other basis — carry the analysis total unrounded and round only the extended amount — gives a different total on a long bill of quantities. The unit-price basis is chosen because it is the one a committee can check: multiply the unit price you wrote by the quantity in the bill and you get exactly the extended amount you wrote. Where the two bases differ on an item, the tool prints the difference as a named figure rather than hiding it.

## Install and run

One binary, nothing outside the Go standard library. With Go 1.25 or later:

```sh
# build it once, then run the binary anywhere
go build -o dupadesk-dpwh-detailed-estimate-builder .
./dupadesk-dpwh-detailed-estimate-builder

# or run it straight from the source directory
go run .

# choose a different port or data file
./dupadesk-dpwh-detailed-estimate-builder -addr 127.0.0.1:8295 -data ~/bids/road-widening.json

# the checks
gofmt -l .
go vet ./...
go test ./...
```

Then open `http://127.0.0.1:8080/`. It binds to the loopback address, so it is not reachable from your network unless you deliberately change `-addr`.

Start under **Pay-item library**: stamp the library with the edition of the references you are working from, then enter the pay items you need, one at a time, with their constants and their source. Then set your markups and ceiling brackets under **Markups & ceilings**, put quantities against the items under **Bill of quantities**, and read the chain under **Abstract of bid**.

## What it stores

One JSON file, at the path given by `-data`, printed when the tool starts and shown in the interface. It holds your pay-item constants, your labour and plant rates, your supplier prices and your live bid — on a competitive tender, the most commercially sensitive figures your business has.

It is written with **owner-only permissions** (mode 0600) and written **atomically** — to a temporary file in the same directory, then renamed into place — so an interrupted write cannot corrupt what you had. Only the user account that runs the tool can read it. Back it up by copying that one file.

Nothing leaves your machine. The interface is embedded in the binary, the tool binds to loopback, and it makes **no outbound network call of any kind**: no account, no telemetry, no analytics, no update check, no third-party script or font, and no connection to any government system.

## Scope and accuracy — what it does NOT do

- **It does not know the Blue Book.** It ships no pay-item constants and will not generate any. It knows only the constants you typed in, and a constant typed wrongly stays wrong.
- **It does not know the OCM or profit ceilings.** It checks your markups against the brackets you entered and against nothing else. An unchecked markup is reported as unchecked, not as compliant.
- **The sheets are not the prescribed forms.** They are this tool's own working layout, in one file (`internal/dupa/layout.go`) so that a column can be moved once. Check them against the bidding documents before submitting.
- **It does not submit anything**, is connected to no procuring entity, and is not a bidding platform.
- **It does not make you eligible, compliant or responsive.** Eligibility, bid security, technical and financial documents and everything else RA 9184 requires are outside this tool entirely.
- **It does not price escalation, taxes, mobilisation, bonds or indirect costs** beyond the OCM and profit you enter. It prices the pay items in your bill from the constants in your library.
- **It is not legal, engineering or procurement advice.** Confirm every constant, every ceiling and every form with your own copy of the references, the current departmental issuances and the bidding documents you were issued.

## Licence

MIT. See [LICENSE](LICENSE).
