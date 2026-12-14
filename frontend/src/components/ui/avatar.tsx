import {
  Avatar as AvatarPrimitive,
  AvatarFallback as AvatarFallbackPrimitive,
  AvatarImage as AvatarImagePrimitive,
} from '@ui-sdk/react/avatar'
import { cva, type VariantProps } from 'class-variance-authority'
import { cn } from '../../lib/utils'

const avatarVariants = cva(
  'relative inline-flex shrink-0 items-center justify-center overflow-hidden rounded-full bg-muted text-muted-foreground select-none',
  {
    variants: {
      size: {
        sm: 'size-8 text-xs',
        default: 'size-10 text-sm',
        lg: 'size-12 text-base',
      },
    },
    defaultVariants: { size: 'default' },
  },
)

type AvatarProps = Omit<Parameters<typeof AvatarPrimitive>[0], 'className'> & VariantProps<typeof avatarVariants> & {
  className?: string
}
type AvatarImageProps = Omit<Parameters<typeof AvatarImagePrimitive>[0], 'className'> & { className?: string }
type AvatarFallbackProps = Omit<Parameters<typeof AvatarFallbackPrimitive>[0], 'className'> & { className?: string }

function Avatar({ className, size, ...props }: AvatarProps) {
  return (
    <AvatarPrimitive
      {...props}
      className={cn(avatarVariants({ size }), className)}
    />
  )
}

function AvatarImage({ className, ...props }: AvatarImageProps) {
  return (
    <AvatarImagePrimitive
      {...props}
      className={cn('h-full w-full object-cover', className)}
    />
  )
}

function AvatarFallback({ className, ...props }: AvatarFallbackProps) {
  return (
    <AvatarFallbackPrimitive
      {...props}
      className={cn('flex h-full w-full items-center justify-center', className)}
    />
  )
}

export { Avatar, AvatarFallback, AvatarImage, avatarVariants }
export type { AvatarFallbackProps, AvatarImageProps, AvatarProps }
