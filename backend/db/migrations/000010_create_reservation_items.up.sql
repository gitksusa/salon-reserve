create table reservation_items (
  id               uuid primary key default gen_random_uuid(),
  tenant_id        uuid not null references tenants (id),
  reservation_id   uuid not null,
  menu_id          uuid not null,
  menu_name        text not null,
  price            int not null check (price >= 0),
  duration_minutes int not null check (duration_minutes > 0),
  created_at       timestamptz not null default now(),
  updated_at       timestamptz not null default now(),
  deleted_at       timestamptz,
  foreign key (tenant_id, reservation_id) references reservations (tenant_id, id),
  foreign key (tenant_id, menu_id) references menus (tenant_id, id)
);
create index reservation_items_reservation_idx on reservation_items (tenant_id, reservation_id);

