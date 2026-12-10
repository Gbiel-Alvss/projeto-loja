const CANAIS_CONFIG: Record<
  string,
  { sigla: string; nome: string; classe: string }
> = {
  mercado_livre: {
    sigla: 'ML',
    nome: 'Mercado Livre',
    classe: 'bg-[#FBBF24]/15 text-[#FBBF24] border-[#FBBF24]/30',
  },
  shopee: {
    sigla: 'SH',
    nome: 'Shopee',
    classe: 'bg-[#FB923C]/15 text-[#FB923C] border-[#FB923C]/30',
  },
  shopify: {
    sigla: 'SP',
    nome: 'Shopify',
    classe: 'bg-[#34D399]/15 text-[#34D399] border-[#34D399]/30',
  },
  woocommerce: {
    sigla: 'WC',
    nome: 'WooCommerce',
    classe: 'bg-[#C084FC]/15 text-[#C084FC] border-[#C084FC]/30',
  },
  sdk: {
    sigla: 'DK',
    nome: 'Site (SDK)',
    classe: 'bg-[#9896FF]/15 text-[#9896FF] border-[#9896FF]/30',
  },
  manual: {
    sigla: 'MN',
    nome: 'Manual',
    classe: 'bg-[#A1A1AA]/15 text-[#A1A1AA] border-[#26262C]',
  },
  generic: {
    sigla: 'WH',
    nome: 'Integração',
    classe: 'bg-[#60A5FA]/15 text-[#60A5FA] border-[#60A5FA]/30',
  },
}

export function nomeCanalAmigavel(canal?: string): string {
  const key = (canal || 'manual').toLowerCase()
  return CANAIS_CONFIG[key]?.nome ?? canal ?? 'Manual'
}

export function CanalEmblema({ canal }: { canal?: string }) {
  const key = (canal || 'manual').toLowerCase()
  const cfg = CANAIS_CONFIG[key] ?? {
    sigla: key.slice(0, 2).toUpperCase() || 'OT',
    nome: canal || 'Outro',
    classe: 'bg-[#A1A1AA]/15 text-[#A1A1AA] border-[#26262C]',
  }
  return (
    <span
      title={cfg.nome}
      className={`inline-flex h-7 w-7 shrink-0 items-center justify-center rounded-full border text-[10px] font-semibold tracking-tight ${cfg.classe}`}
    >
      {cfg.sigla}
    </span>
  )
}
