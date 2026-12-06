# Intake forms and client projects

Clients can work on projects with you from the portal, and you can send them forms to gather what you need before the work starts.

## Projects in the portal

Each project has a **Discussion**. You and the client's contacts post messages and attach files, up to 10 files of 25 MB each per message. Tick **Staff only** to leave a note the client never sees. Every file shared in the discussion is listed under **Files**.

The **Client portal** panel on the project page chooses what the client sees:

- **Show this project in the portal.** Turn it off to keep a project, its discussion, and its files out of the portal.
- **Tasks not marked staff only**, with the progress bar.
- **Milestones and their fees.**

When staff post where the client can see it, the client's contacts get an email. When the client posts, it shows in the client's activity, publishes the `projects.comment_posted` automation event, and sends agents the `projects.client_commented` signal.

## Building a form

Open **Forms** and choose **New form**. Start from a template or from a blank form, then add questions:

| Type | The client answers with |
| --- | --- |
| Short text, Long text | Text |
| Number, Date, Web address, Email | One value, checked for its kind |
| Choose one, Choose several | Choices you list |
| Yes or no | A tick box |
| File upload | Up to 10 files, 25 MB each |
| Table | Rows under columns you name, such as one row per staff member. Starting rows are optional, and the client can add more |
| Section heading | Nothing. A heading with text between questions. Markdown works |

Questions are optional unless you tick **Required**. The form's introduction, a section's text, and a question's help can use Markdown.

Each question has a key, made from its label, that automations and agents read answers by. It stays the same when you rename the question. Changing a form doesn't change forms you already sent, because each one keeps the questions it was sent with.

### Filling fields from answers

**Fills in** copies an answer into a field once the client submits:

- a client custom field,
- a project's name, description, or due date,
- a project custom field.

Project fields fill when the form was sent for a project, or when the form creates one. An answer that doesn't fit its field, such as a choice the field no longer offers, stays only in the answers.

### Forms clients start

Tick **Clients can start this form themselves** to list it under **Forms** in the portal. Set **When it's submitted for no record** to **Create a project** for a new project request. Submitting it creates the project, fills it from the answers, and attaches the form to it.

## Sending a form

Send a form from the client's **Forms** tab, or **Send a form** on a project page. Choose the record it's for, an optional due date, and a note. The client's contacts get an email with a link.

Clients can **Save and finish later** as often as they like before they **Send answers**. Their answers are kept as they go, and staff can see them as **Answers so far**. Once a form is submitted it's locked, until staff choose **Reopen for changes**. Answers stay filled in, and files stay unless the client uploads new ones for that question.

When a client submits a form you sent, you get an email. Every submission shows in the client's activity, publishes `forms.form_submitted`, and sends agents the `forms.form_submitted` signal. Sending publishes `forms.request_sent`.

Don't use forms for health or other sensitive personal information, such as a medical consent form. Tradehall stores answers like any other client record.

## Permissions

| Permission | Allows |
| --- | --- |
| `forms.forms.manage` | Building and archiving forms |
| `forms.requests.view` | Seeing sent forms and their answers |
| `forms.requests.send` | Sending forms, reopening them, and deleting them |

## For agents and MCP clients

`forms_list_forms`, `forms_send`, `forms_list_requests`, and `forms_get_request`. Another module offers its records to forms through `FormTargets`; see [Writing a module](modules.md).
