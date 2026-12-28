create table tenant_site_settings (
  tenant_id     uuid primary key references tenants (id),
  template_type text not null,
  mood          text,
  created_at    timestamptz not null default now(),
  updated_at    timestamptz not null default now()
);
