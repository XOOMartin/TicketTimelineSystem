import { useState } from 'react'

import PageLayout from 'components/layouts/PageLayout'
import PhaseSettings from 'components/organisms/PhaseSettings'
import WorkflowSettings from 'components/organisms/WorkflowSettings'

import styles from 'styles/Maintenance.module.css'

const SECTIONS = [
  { key: 'types', label: 'Ticket types', hint: 'Each type’s phases and steps' },
  { key: 'phases', label: 'Phases', hint: 'The columns every type picks from' },
] as const

type Section = (typeof SECTIONS)[number]['key']

// Maintenance: admins set up each ticket type (the phases it uses and its
// steps) and the phases themselves (the columns every type picks from). Both
// stay mounted, so changes not yet saved in one survive a look at the other.
export default function Maintenance() {
  const [section, setSection] = useState<Section>('types')

  return (
    <PageLayout
      title="Maintenance"
      heading="Maintenance"
      subheading="Set up each ticket type: the phases its rows use and the steps it goes through."
      requireAdmin
    >
      <div className={styles.sections} role="tablist" aria-label="Maintenance">
        {SECTIONS.map((s) => (
          <button
            key={s.key}
            type="button"
            role="tab"
            aria-selected={section === s.key}
            className={section === s.key ? `${styles.section} ${styles.sectionActive}` : styles.section}
            onClick={() => setSection(s.key)}
          >
            {s.label}
            <span>{s.hint}</span>
          </button>
        ))}
      </div>

      <div role="tabpanel" hidden={section !== 'types'}>
        <WorkflowSettings />
      </div>
      <div role="tabpanel" hidden={section !== 'phases'}>
        <PhaseSettings />
      </div>
    </PageLayout>
  )
}
