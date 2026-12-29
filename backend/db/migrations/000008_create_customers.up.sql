create table customers (
  id              uuid primary key default gen_random_uuid(),
  tenant_id       uuid not null references tenants (id),
  name_kana       text not null,            -- 「セイ メイ」と空白1つで区切る
  name            text,
  phone_number    text check (phone_number ~ '^[0-9]+$'),  -- 数字だけ
  email           text,
  counseling_note text,
  note            text,
  created_at      timestamptz not null default now(),
  updated_at      timestamptz not null default now(),
  deleted_at      timestamptz,
  unique (tenant_id, id)
);
create unique index customers_identity_key on customers (tenant_id, phone_number, name_kana)
  where deleted_at is null and phone_number is not null;

