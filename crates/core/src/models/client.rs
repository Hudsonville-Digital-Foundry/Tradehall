use laravel::model::{Faker, HasMany, IntoCreate, create, factory, model};
use laravel::time::Timestamp;

use crate::models::User;

#[model]
pub struct Client {
    pub id: i64,
    pub name: String,
    pub email: Option<String>,
    pub phone: Option<String>,
    pub notes: Option<String>,
    pub created_at: Timestamp,
    pub updated_at: Timestamp,

    #[has_many]
    pub users: HasMany<User>,
}

#[factory(Client)]
pub struct ClientFactory;

impl ClientFactory {
    fn definition(fake: &mut Faker) -> impl IntoCreate<Client> {
        create!(Client {
            name: fake.company(),
            email: fake.unique().email(),
        })
    }
}

impl Client {
    /// Where email for this client goes: its portal contacts, or the client's own address when it
    /// has none.
    pub async fn recipients(client_id: i64) -> laravel::Result<Vec<(String, String)>> {
        let contacts = User::query()
            .filter(User::client_id.eq(client_id))
            .order_by(User::id)
            .get()
            .await?;

        if !contacts.is_empty() {
            return Ok(contacts.into_iter().map(|user| (user.email, user.name)).collect());
        }

        let client = Client::find_or_fail(client_id).await?;

        Ok(client.email.map(|email| vec![(email, client.name)]).unwrap_or_default())
    }
}
