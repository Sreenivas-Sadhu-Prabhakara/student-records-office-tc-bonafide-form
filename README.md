# Student Records Office: TC, Bonafide & Form 137/138 Generator

A free, single-binary tool for a small school's records office. It keeps the student master and each year's grades, and issues serial-numbered **transfer certificates**, **bonafide certificates** and **progress reports** (India), and **good-moral certificates**, **School Form 9** (formerly Form 138, the report card) and **School Form 10** (formerly Form 137, the permanent record) (Philippines), with an **append-only, hash-chained issuance register** that refuses a second original and reprints exactly what was issued.

It runs on your own computer, serves its interface from the binary on the loopback address, and stores everything in one JSON file. It makes **no outbound network call of any kind**.

Part of [Open MSME](https://sreenivas-sadhu-prabhakara.github.io/openmsme/): free, open-source tools for micro and small businesses in India and the Philippines.
Explainer site: <https://sreenivas-sadhu-prabhakara.github.io/student-records-office-tc-bonafide-form/>

Related Open MSME tools: [verifiable-cert-issuer](https://sreenivas-sadhu-prabhakara.github.io/verifiable-cert-issuer/) (skill certificates with public verification), [admission-intake-document-checklist](https://sreenivas-sadhu-prabhakara.github.io/admission-intake-document-checklist/) (the other end of a transfer), [fee-installment-dropout-risk-tracker](https://sreenivas-sadhu-prabhakara.github.io/fee-installment-dropout-risk-tracker/).

## What it does

- **Student master.** Names, date of birth, parents or guardian, admission details, and the identifiers each country uses (LRN in the Philippines; APAAR ID and PEN in India). Look-alike names ("Juan Dela Cruz" and "juan dela-cruz") are shown before a second record is added; one LRN or one admission number cannot belong to two students. Every correction is logged field by field.
- **Academic history.** One record per school year: grade or class, section, adviser, the grading scheme (four quarters, three terms, semesters for senior high, or two terms), each subject's period grades, final grade and remarks, the general average, promotion remarks and attendance. Earlier years at another school can be added for the permanent record. **The school types every grade, including finals and the general average; the tool computes none.** A blank is printed as a dash and explained, never as zero. A comma in a grade (`85,5`) is refused rather than guessed. For Philippine years the tool shows the scheme it expects (four quarters up to 2025-2026, three terms from 2026-2027, semesters for Grades 11 and 12, descriptive entries for Grade 1 from 2026-2027) beside the record, without enforcing it.
- **Documents from one layout file.** Every title, field label and certificate sentence is in `internal/records/layout.go`. A preview shows the document before anything is recorded. Each document carries its serial, the date of issue, a check code and a QR.
- **The issuance register.** Issue, duplicate, reprint, cancel and (for CBSE schools) a note of the date a TC went on the website are entries appended to the register; nothing is edited or deleted. A document's state is replayed from the entries.
  - A **transfer certificate** is issued once: a second original is refused while one is in force. A lost original gets a **duplicate** (`TC-2026-0007/D1`), marked DUPLICATE on the paper and reproducing the original's content. A mistake is fixed by a **corrected** document that names the one it replaces and why; the old one is marked replaced.
  - One report card (SF9 or progress report) is in force per student per school year. SF10 copies and certificates may be issued as often as needed; the same certificate for the same purpose twice in a day asks for confirmation.
  - A **reprint** is drawn from the document exactly as issued, not from today's master, and is numbered (print 2, 3, …). A print number the register has not recorded is refused.
  - **Serials** run per document type per calendar year (`TC-2026-0001`). A cancelled number is never reused.
  - The machine's clock may not run behind the last entry, so nothing can be back-dated. The date the office states (date of leaving, date of application, website date) is kept separately from the time the entry was recorded.
  - **Tamper-evident**: each entry stores the SHA-256 of the one before it, with a version tag (`sro-entry-v1`). Editing, removing or reordering an entry in the data file breaks the chain at that entry; the register tab and the Verify tab name where, and nothing more can be recorded until the file is restored.
- **Master corrections name what they leave behind.** If a student's details or a year's grades change after documents were issued, the tool lists the documents still in force that carry the old values before it saves, so the office can issue corrected ones. A school year typed in late (say, a year at the previous school) does the same for the SF10, TC or post-TC certificate in force that it is missing from.
- **Verify a paper.** Scan the QR (it holds `SRO1 <serial> <SHA-256 of the document>`) or type the serial and the 12-character check code. The answer is one of: matches (and whether the document is in force, cancelled or replaced, how many prints and duplicates exist), does not match, **not in this register**, or register damaged. A match only says the code is right for that serial; the record as issued is shown so the registrar can compare the paper line by line.
- **Export.** The register downloads as CSV (`issuance-register.csv`; cells that start like a spreadsheet formula are quoted). Each document prints on A4 from its own page.

## Who it's for

Small private schools, junior colleges and TVET centres in India and the Philippines whose records office still writes TCs and report cards by hand, with no serial control, and finds the duplicates and lost records exactly when a parent is waiting at the counter.

## The rules it implements

| Rule | What the tool does with it | Source, date checked |
|---|---|---|
| DepEd School Form 9 (formerly Form 138, report card) and School Form 10 (formerly Form 137, permanent record) | Prints "School Form 9 (SF9), formerly Form 138" and "School Form 10 (SF10), formerly Form 137". The layout is the tool's own, not the DepEd template. | [theoceaned.com](https://theoceaned.com/blog/deped-school-forms-sf1-sf9-automated), [depedclub.com](https://depedclub.com/official-deped-sf9-school-form-9-2026-2027/), [gurotayo.com](https://www.gurotayo.com/2026/09/latest-update-deped-official-school.html), checked 22 December 2026 (secondary sites; the order texts could not be opened) |
| DepEd Orders 009 and 015, s. 2026: three terms from school year 2026-2027; semester version for senior high; descriptive Grade 1 card | Supports four quarters (past years), three terms, semesters and descriptive entries; shows the expected scheme beside each Philippine year. The 20/50/30 term weights are **not** used: the school enters final grades. | Same sources, checked 22 December 2026, as reported, not read in the order text |
| DepEd Order 22, s. 2012: the LRN is a permanent 12-digit number | Refuses an LRN that is not 12 digits, and one LRN on two learners | [deped.gov.ph/?p=8566](https://deped.gov.ph/?p=8566), looked up 29 December 2026 |
| Republic Act 12327, Basic Education Voucher Assistance Act (November 2026), beside RA 8545 | Schools may not withhold report cards, diplomas or transfer papers because voucher money is late. The tool has **no "hold records" option** of any kind, and says so on the Issue tab for Philippine schools. | [Manila Times, 21 Nov 2026](https://www.manilatimes.net/2026/11/21/news/national/marcos-signs-basic-education-voucher-law/2475003), [lawphil.net](https://lawphil.net/statutes/repacts/ra2026/ra_12327_2026.html), checked 22 December 2026 (through press reports); RA 8545 named only, not re-read |
| CBSE Affiliation Bye-Laws, Appendix IX (mandatory public disclosure), clause 2.4.9 as restated by Circular No. 1/2026 of 12 January 2026: copies of TCs issued go on the school website | For a CBSE-affiliated school, lists TCs not yet marked as on the website and records the office's own note of the date. It publishes nothing. | [school-hosted copy of the circular](https://psbbmillenniumschool.org/wp-content/uploads/2026/01/circular-1.pdf), checked 22 December 2026 |
| State education-board transfer-certificate rules (India) | **Not checked.** Each board prescribes its own format. The TC layout here is the tool's own working layout with the fields such certificates commonly carry; check it against your board's format before issuing. | none: NOT SETTLED in the law check of 22 December 2026 |
| APAAR ID and PEN (India) | Stored and printed as typed; their format is not checked. | not looked up |

## Install and run

You need Go 1.25 or later.

```sh
go build
./student-records-office-tc-bonafide-form -addr 127.0.0.1:8080 -data ./student-records-office-tc-bonafide-form-data.json
```

Open the address it prints. Start under **School & data** (country and name), add a student and a school year under **Students & grades**, then issue from **Issue a document**.

Tests: `gofmt -l . && go vet ./... && go test ./...`

## Who can read the data

Everything is in the one data file named by `-data`: children's names, dates of birth, parents' names, LRN/APAAR/PEN, grades and every issued document. It is written with permissions `0600`, so only the account that runs the tool can read it (and anyone with administrator rights on the computer, or with the backup copies you make). No identifier appears in the console output or in an exported file name. The tool has **no login**: it answers only requests addressed to the loopback host and only JSON writes, so a web page elsewhere cannot drive it, but anyone sitting at the computer can. Do not expose it on a network.

## Scope and accuracy: what it does NOT do

- **No layout here is a reproduction of a prescribed form.** The SF9 and SF10 layouts are the tool's own working layouts: SF9 here carries no monthly attendance grid and no observed values (core values) section, and SF10 carries no eligibility-for-admission block. The Indian TC follows no particular board. This is said on screen, on every document's foot, and here.
- It computes no grade, average, transmutation, rounding or promotion decision.
- It does not track discipline. The good-moral certificate requires the name of whoever confirmed the conduct record, kept in the register; the tool cannot check it.
- Verification is local. A receiving school cannot check a paper online: it contacts the office, which checks the serial and code here. The QR is for the office's own scanner. The check code proves the code belongs to that serial's record, not that the paper's text is unaltered.
- The browser can print any page it shows. The register records reprints and numbers them on the paper, but cannot stop someone printing the same page twice.
- No sync between computers, no backup of its own, no import from other software.
- It does not generate the CBSE Appendix IX disclosure (sections A to E); it only tracks the TC-publishing step.
- It never withholds a document for unpaid fees, in either country.
