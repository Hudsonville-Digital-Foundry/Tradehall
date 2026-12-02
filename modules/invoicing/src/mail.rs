use laravel::mail::Mailable;
use serde::Serialize;

#[derive(Mailable, Serialize)]
#[mail(subject = "Invoice {number} from {business}", view = "invoicing::mail.issued")]
pub struct InvoiceIssuedMail {
    pub business: String,
    pub number: String,
    pub total: String,
    pub due_on: String,
    pub url: String,
}

#[derive(Mailable, Serialize)]
#[mail(subject = "Payment received for {number}", view = "invoicing::mail.receipt")]
pub struct ReceiptMail {
    pub business: String,
    pub number: String,
    pub total: String,
    pub url: String,
}
