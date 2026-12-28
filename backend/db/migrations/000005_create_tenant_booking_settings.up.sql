create table tenant_booking_settings (
  tenant_id                  uuid primary key references tenants (id),
  is_staff_selection_enabled boolean not null default false,
  open_time                  time not null default '10:00',
  close_time                 time not null default '19:00',
  closed_weekdays            smallint[] not null default '{0}',  -- 0=日曜
  web_cutoff_hours           int not null default 24 check (web_cutoff_hours >= 0),
  is_customer_change_enabled boolean not null default true,      -- お客様の変更・キャンセル
  change_cutoff_hours        int not null default 24 check (change_cutoff_hours >= 0),
  max_active_reservations    int not null default 2 check (max_active_reservations > 0),
  created_at                 timestamptz not null default now(),
  updated_at                 timestamptz not null default now(),
  check (open_time < close_time),
  check (closed_weekdays <@ '{0,1,2,3,4,5,6}'::smallint[] and cardinality(closed_weekdays) < 7)
);
