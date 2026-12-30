create table treatment_record_items (
  id                  uuid primary key default gen_random_uuid(),
  tenant_id           uuid not null references tenants (id),
  treatment_record_id uuid not null,
  menu_id             uuid,                   -- 当日の追加など、メニューにないものはnull
  menu_name           text not null,
  price               int not null check (price >= 0),
  duration_minutes    int check (duration_minutes > 0),
  created_at          timestamptz not null default now(),
  updated_at          timestamptz not null default now(),
  deleted_at          timestamptz,
  foreign key (tenant_id, treatment_record_id) references treatment_records (tenant_id, id),
  foreign key (tenant_id, menu_id) references menus (tenant_id, id)
);
create index treatment_record_items_record_idx on treatment_record_items (tenant_id, treatment_record_id);
