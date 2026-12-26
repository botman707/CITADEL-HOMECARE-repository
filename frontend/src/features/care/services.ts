import type { IconName } from '../../components/Icon'

type CareServiceOffering = {
  title: string
  copy: string
  icon: IconName
}

export const careServiceOfferings = [
  {
    title: 'Wound care & dressings',
    copy: 'Care for leg and pressure ulcers, as well as surgical wounds.',
    icon: 'care',
  },
  {
    title: 'Clinical treatments',
    copy: 'PEG tube feeding and prescribed injections, including insulin.',
    icon: 'therapy',
  },
  {
    title: 'Long-term condition care',
    copy: 'Support with dementia, catheter care and tracheostomy care.',
    icon: 'heart',
  },
  {
    title: 'Palliative & end-of-life care',
    copy: 'End-of-life care and palliative support.',
    icon: 'users',
  },
  {
    title: 'Personal care',
    copy: 'Help with washing, dressing and grooming.',
    icon: 'home',
  },
  {
    title: 'Medication support',
    copy: 'Medication support and administration where appropriate.',
    icon: 'shield',
  },
  {
    title: 'Continence care',
    copy: 'Respectful continence care tailored to individual needs.',
    icon: 'care',
  },
] as const satisfies readonly CareServiceOffering[]
