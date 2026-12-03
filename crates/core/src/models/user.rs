use laravel::auth::{Authenticatable, RememberToken};
use laravel::hash::PasswordHash;
use laravel::mail::Address;
use laravel::model::{BelongsTo, Faker, IntoCreate, create, factory, model};
use laravel::time::Timestamp;

use crate::models::{Client, Role};

#[model]
#[derive(Authenticatable)]
pub struct User {
    pub id: i64,
    pub name: String,
    pub email: String,
    pub email_verified_at: Option<Timestamp>,
    #[serde(skip)]
    pub password: PasswordHash,
    #[serde(skip)]
    pub remember_token: Option<RememberToken>,
    pub client_id: Option<i64>,
    pub role_id: Option<i64>,
    pub deactivated_at: Option<Timestamp>,
    pub created_at: Timestamp,
    pub updated_at: Timestamp,

    #[belongs_to]
    pub client: BelongsTo<Option<Client>>,
    #[belongs_to]
    pub role: BelongsTo<Option<Role>>,
}

impl User {
    /// Staff work for the service business; everyone else is a client's contact.
    pub fn is_staff(&self) -> bool {
        self.client_id.is_none()
    }

    /// Deactivated users can't log in, and hold no permissions.
    pub fn is_active(&self) -> bool {
        self.deactivated_at.is_none()
    }

    /// Accounts with an address under the reserved `.invalid` domain, such as an AI agent's,
    /// never receive email or log in with a password.
    pub fn is_service_account(&self) -> bool {
        self.email.ends_with(".invalid")
    }

    pub fn belongs_to_client(&self, client_id: i64) -> bool {
        self.client_id == Some(client_id)
    }

    pub async fn can(&self, permission: &str) -> laravel::Result<bool> {
        crate::access::allows(self, permission).await
    }
}

impl From<&User> for Address {
    fn from(user: &User) -> Self {
        Address::new(&user.email).with_name(&user.name)
    }
}

#[factory(User)]
pub struct UserFactory;

impl UserFactory {
    fn definition(fake: &mut Faker) -> impl IntoCreate<User> {
        create!(User {
            name: fake.name(),
            email: fake.unique().email(),
            email_verified_at: laravel::now(),
            password: "password",
        })
    }
}
