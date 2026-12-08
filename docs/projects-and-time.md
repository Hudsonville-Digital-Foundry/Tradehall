# Projects and time

Projects track a piece of work for a client on a task board with milestones. Timesheets log hours against a client. Both hand what they bill to invoicing, so it shows up as unbilled work on the client (see [Invoices, quotes, and payments](invoices-and-payments.md)).

## Projects

Start one from Projects, New project (`N P`), or from a client's Projects tab. A project has a task board with To do, Doing, and Done columns, optional due dates, and milestones. Tasks can be internal, which keeps them off the client's view.

A milestone is a deliverable with a fixed fee. Completing it hands the fee to invoicing as unbilled work, and when the invoice that bills it is paid, the milestone shows as paid. Mark the project completed when the work is done.

Clients see a project in the portal with its discussion and files, and with its tasks and milestones when you choose to show them. The portal side, the discussion, and intake forms tied to a project are covered in [Intake forms and client projects](intake-forms.md).

## Time

The Time tab on a client logs hours worked on a date, in quarter hours up to 24, with a description. Every entry goes to invoicing as unbilled work at `TIMESHEETS_HOURLY_RATE` per hour (125.00 unless set) and shows "Sent to billing". Agents and MCP clients log time with `timesheets_log_time`.

Timesheets is also the smallest module in the codebase, so [Writing a Tradehall module](modules.md) uses it as the example of how a module plugs in.

## For agents and automations

MCP clients and agents can list and read projects, add tasks, move tasks between columns, and log time. Agents can be set to act when a client posts on a project. Automations can run on these events (see [Automations](automations.md)):

| Event | When |
| --- | --- |
| `projects.project_created` | Staff, an agent, or an intake form created a project |
| `projects.task_added` | A task was added to a project |
| `projects.task_moved` | A task changed columns, with `from` and `to` |
| `projects.milestone_completed` | A milestone was marked complete |
| `projects.project_completed` | A project was marked completed |
| `projects.comment_posted` | Someone posted on a project's discussion where the client can see it |
| `timesheets.time_logged` | Someone logged time for a client |

## Permissions

| Permission | Lets a person |
| --- | --- |
| `projects.projects.view` | See projects and a client's Projects tab |
| `projects.projects.manage` | Create projects and manage their tasks, milestones, and portal settings |
| `timesheets.time.log` | See the Time tab and log time |
