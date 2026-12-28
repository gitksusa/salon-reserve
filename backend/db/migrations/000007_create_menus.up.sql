create table menus (
  id               uuid primary key default gen_random_uuid(),
  tenant_id        uuid not null references tenants (id),
  name             text not null,
  description      text,
  price            int not null check (price >= 0),
  duration_minutes int not null check (duration_minutes > 0),
  is_active        boolean not null default true,
  created_at       timestamptz not null default now(),
  updated_at       timestamptz not null default now(),
  deleted_at       timestamptz,
  unique (tenant_id, id)
);
