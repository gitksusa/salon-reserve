create table treatment_records (
  id              uuid primary key default gen_random_uuid(),
  tenant_id       uuid not null references tenants (id),
  customer_id     uuid not null,
  staff_id        uuid not null,
  reservation_id  uuid,                       -- 予約なしの来店はnull
  visited_on      date not null,              -- 来店日（日本時間）
  total_price     int check (total_price >= 0),
  content         text,                       -- 施術内容
  note            text,
  idempotency_key text,                       -- 手入力の二度押し防止
  created_at      timestamptz not null default now(),
  updated_at      timestamptz not null default now(),
  deleted_at      timestamptz,
  unique (tenant_id, id),
  foreign key (tenant_id, customer_id) references customers (tenant_id, id),
  foreign key (tenant_id, staff_id) references staff (tenant_id, id),
  -- 予約から作る記録は、顧客も予約と一致させる
  foreign key (tenant_id, reservation_id, customer_id) references reservations (tenant_id, id, customer_id)
);
-- 1つの予約に、有効な記録は1件だけ
create unique index treatment_records_reservation_key on treatment_records (tenant_id, reservation_id)
  where reservation_id is not null and deleted_at is null;
create unique index treatment_records_idempotency_key on treatment_records (tenant_id, idempotency_key)
  where idempotency_key is not null;
create index treatment_records_customer_idx on treatment_records (tenant_id, customer_id, visited_on);
