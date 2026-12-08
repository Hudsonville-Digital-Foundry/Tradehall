# Checkups

The checkups module runs Tech Checkups: a checklist you fill in on your phone at a lead's or client's business. Every yes-or-no question answered **No** or **Unsure** becomes a finding, rated by risk, with words written for the client and a recommendation. Finishing a checkup moves its lead to Checkup done. Its report goes to the client, and its proposal offers a plan priced from what you found.

## The default checklist

Tradehall comes with a **Tech Checkup** checklist of about 60 questions in 11 sections:

| Section | What it looks at |
| --- | --- |
| The business | People, devices, locations, regulations, who helps with IT now, what bothers them most |
| Internet and network | Backup internet, the firewall and its firmware, remote desktop exposure, default passwords, guest and IoT separation, Wi-Fi security, battery backup |
| Computers | Supported operating systems, updates, disk encryption, admin rights, screen locks, age |
| Endpoint protection | Managed EDR and whether anyone watches its alerts |
| Accounts and sign-in | MFA on email, admin consoles, and finance apps, separate admin accounts, former employees, password managers, shared logins |
| Email | The email service, SPF/DKIM/DMARC, filtering, external banners, the domain registrar |
| Backups | Daily, offsite and immutable, Microsoft 365 or Google Workspace, tested restores, encryption, recovery time |
| Servers and shared files | Where files live, server and NAS patching, file permissions |
| People and policies | Security training, payment verification, an incident plan, joiner and leaver checklists, an inventory, vendor access |
| Cyber insurance | Whether they have it, the carrier and renewal, whether their last application matches what you found, past incidents |
| The office | The network closet, printers, phones, cameras and door access |

Questions marked **Insurance** are the ones cyber insurance applications ask about, such as MFA, EDR, backups, and training. It's a starting point: change it as you learn what matters to your clients.

## Running a checkup

Choose **Start a checkup** on the Checkups page or a client's Checkups tab. Pick the lead (leads with a checkup booked come first) or the client, the checklist, and the day.

On the checkup page:

- Tap **Yes**, **No**, **Unsure**, or **N/A** for each question. Tap the same answer again to clear it. Text and number questions save when you leave the field.
- **Tip** shows what to look at. Clients never see tips.
- A **No** or **Unsure** answer opens the finding: change its risk (critical, high, medium, or low) or reword it for this client. Leave the words empty to use the checklist's.
- **Add note** keeps what you saw. Notes are for staff.
- **Add photo** opens the camera. Photos go on the question, or on the checkup as a whole from the Photos panel. Photos are kept where your uploads go (Settings > File storage); JPEG, PNG, GIF, and WebP up to 15 MB.
- **Jump to** moves between sections, and the bar at the top counts what's answered.

The Findings panel lists every finding, worst first. When you're done, write a summary and choose **Finish checkup**. Unanswered questions don't stop you. A finished checkup's answers are locked; **Reopen** unlocks them.

Finishing moves the checkup's lead from New or Checkup booked to Checkup done, with the finding count in the lead's history. When the lead becomes a client, its checkups move to the client's Checkups tab.

## The report

A finished checkup has a report for the client: the summary, a count of findings by risk, each finding grouped as Fix now, Fix soon, Plan to fix, or Worth doing with its recommendation, and **Cyber insurance readiness**, which lists every insurance question as In place, Missing, To confirm, or Not needed. Tips, notes, and photos stay with staff.

Choose **View the report** to read it, then **Print or save as PDF** to hand it over or email it. For a client, **Share in the client's portal** puts it under Checkups in their portal, where they can print it too. **Take it down** removes it. A lead has no portal yet, so print theirs.

## The proposal

**Write the proposal** on a finished checkup drafts a proposal from it:

- The body is written for you: what you found, grouped by risk with recommendations, the summary, cyber insurance readiness with the gaps listed, and the plan you offer.
- Pick a plan from Settings > Agreement plans. Per-user and per-device plans fill in the count from the checkup's head count questions.
- Add one-time work, such as onboarding, as pricing lines. They're invoiced when the client accepts.

A lead gets a client record so the proposal can go to them, and stays a lead until they accept. The draft opens in Proposals to read over and send. Sending it moves the lead to Proposal sent. When the client accepts, the lead is won as that client, and the plan starts as an agreement that day for the count you chose. Its first month bills through agreements as usual.

## Editing checklists

Settings > Checkup checklists lists your checklists. Edit one to rename it, reorder sections and questions, or change a question's tip, risk, finding, and recommendation. **Copy** makes a new checklist from an existing one, and **New empty checklist** starts from nothing. Uncheck **Offer it for new checkups** to retire one.

A checkup copies its checklist when it starts, so editing a checklist never changes a checkup already underway or finished.

## Permissions

| Permission | Allows |
| --- | --- |
| `assessments.assessments.view` | Seeing checkups, their findings, and photos |
| `assessments.assessments.manage` | Starting, filling in, finishing, reopening, deleting, and sharing checkups. Writing a proposal also needs `proposals.proposals.manage` |
| `assessments.templates.manage` | Editing checkup checklists |

## Automations, agents, and MCP

Automations can run when a checkup starts (`assessments.assessment_started`) or finishes (`assessments.assessment_completed`, with its findings worst first and a count by risk). Agents and MCP clients get `assessments_list` and `assessments_get`, which returns every answer, note, and finding, checked against the same permissions as the pages.
