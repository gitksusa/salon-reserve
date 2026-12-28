create table staff (
  id         uuid primary key default gen_random_uuid(),
  tenant_id  uuid not null references tenants (id),
  user_id    uuid,                          -- その店舗に所属する人だけを結びつける
  name       text not null,
  profile    text,
  photo_url  text,
  is_active  boolean not null default true,
  created_at timestamptz not null default now(),
  updated_at timestamptz not null default now(),
  deleted_at timestamptz,
  unique (tenant_id, id),
  foreign key (tenant_id, user_id) references tenant_users (tenant_id, user_id)
);
