create extension if not exists btree_gist;

create table reservations (
  id                uuid primary key default gen_random_uuid(),
  tenant_id         uuid not null references tenants (id),
  customer_id       uuid,
  staff_id          uuid not null,
  kind              text not null check (kind in ('booking', 'block')),
  source            text not null check (source in ('web', 'owner')),
  status            text not null check (status in ('confirmed', 'completed', 'cancelled')),
  is_nominated      boolean not null default false,
  start_at          timestamptz not null,
  end_at            timestamptz not null,
  total_price       int not null default 0 check (total_price >= 0),
  guest_name_kana   text,                   -- 予約時に入力された内容の控え
  guest_phone       text,
  guest_email       text,
  contact_method    text check (contact_method in ('email', 'phone')),
  visit_type        text check (visit_type in ('first', 'repeat')),
  request_note      text,
  idempotency_key   text,                   -- 二度押し防止
  integration_key   text,                   -- 将来の外部連携用
  changed_at        timestamptz,
  changed_by        text check (changed_by in ('customer', 'owner')),
  previous_start_at timestamptz,            -- 直前の変更前の日時
  cancelled_at      timestamptz,
  cancelled_by      text check (cancelled_by in ('customer', 'owner')),
  version           int not null default 1, -- 更新のたびに1増やし、古い画面からの上書きを防ぐ
  created_at        timestamptz not null default now(),
  updated_at        timestamptz not null default now(),
  deleted_at        timestamptz,
  unique (tenant_id, id),
  check (start_at < end_at),
  -- WEB予約の必須項目
  constraint reservations_web_required check (
    source <> 'web' or (
      kind = 'booking' and idempotency_key is not null
      and guest_name_kana is not null and guest_phone is not null and guest_phone ~ '^[0-9]+$'
      and guest_email is not null and contact_method is not null and visit_type is not null
    )
  ),
  -- 取消の状態と、取消の日時・取消した人を一致させる
  constraint reservations_cancel_state check (
    (status = 'cancelled') = (cancelled_at is not null)
    and (status = 'cancelled') = (cancelled_by is not null)
  ),
  -- 変更の日時・変更した人・直前の日時は必ずそろえる
  constraint reservations_change_state check (
    (changed_at is null) = (changed_by is null)
    and (changed_at is null) = (previous_start_at is null)
  ),
  unique (tenant_id, id, customer_id),       -- 施術記録の顧客を予約と一致させるため
  -- 予約には顧客が必要。「予約不可」は顧客を持たず、来店完了にもできない
  check (
    (kind = 'booking' and customer_id is not null)
    or (kind = 'block' and customer_id is null and status <> 'completed')
  ),
  foreign key (tenant_id, customer_id) references customers (tenant_id, id),
  foreign key (tenant_id, staff_id) references staff (tenant_id, id),
  -- 同じ担当者の時間の重なりをDBでも拒否する
  constraint reservations_no_overlap exclude using gist (
    tenant_id with =, staff_id with =, tstzrange(start_at, end_at) with &&
  ) where (status in ('confirmed', 'completed') and deleted_at is null)
);
create unique index reservations_idempotency_key on reservations (tenant_id, idempotency_key)
  where idempotency_key is not null;
create unique index reservations_integration_key on reservations (tenant_id, integration_key)
  where integration_key is not null and deleted_at is null;
create index reservations_start_idx on reservations (tenant_id, start_at);
create index reservations_customer_idx on reservations (tenant_id, customer_id);

